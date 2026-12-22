package controllers_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/i18n"
	. "github.com/BeamFoundry/rays/pkg/i18n/locales"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type validatedPayload struct {
	Email string `json:"email" validate:"required,email"`
}

type validatorController struct {
	EchoController
	RequestMapping `Path:"/val"`
}

func (this *validatorController) Check(
	_ struct {
		RequestMapping `Path:"/check" Method:"POST"`
	},
	c *echo.Context,
) error {
	var p validatedPayload
	if err := c.Bind(&p); err != nil {
		return err
	}
	if err := c.Validate(&p); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	return c.String(http.StatusOK, p.Email)
}

type secondaryValidatorController struct {
	EchoController
	EchoServer     `Name:"secondary"`
	RequestMapping `Path:"/val"`
}

func (this *secondaryValidatorController) Check(
	_ struct {
		RequestMapping `Path:"/check" Method:"POST"`
	},
	c *echo.Context,
) error {
	var p validatedPayload
	if err := c.Bind(&p); err != nil {
		return err
	}
	if err := c.Validate(&p); err != nil {
		return c.String(http.StatusBadRequest, err.Error())
	}
	return c.String(http.StatusOK, p.Email)
}

type i18nValidatorConfig struct {
	Configuration
	holder    *ThreadLocaleContextHolder
	src       *DefaultMessageSource
	validator *DefaultMessageSourceValidator
}

func (this i18nValidatorConfig) New() *i18nValidatorConfig {
	this.holder = ThreadLocaleContextHolder{}.New(Locales.EN)
	this.src = DefaultMessageSource{}.New(Locales.EN)
	this.validator = DefaultMessageSourceValidator{}.New(this.holder, this.src)
	return &this
}

func (this *i18nValidatorConfig) PostConstruct() Error {
	if err := this.src.DefaultMessageBundle().LoadValidationTranslation(ValidationTranslations.EN); err != nil {
		return NewErrorFrom(err)
	}
	return nil
}

func (this *i18nValidatorConfig) MessageSourceValidator() *DefaultMessageSourceValidator {
	return this.validator
}

type customEchoValidator struct {
	tag string
}

func (v *customEchoValidator) Validate(_ any) error {
	return echo.NewHTTPError(http.StatusUnprocessableEntity, v.tag)
}

type customValidatorConfig struct {
	Configuration
}

func (this *customValidatorConfig) SecondaryValidator(
	_ struct {
		EchoServer `Name:"secondary"`
	},
) echo.Validator {
	return &customEchoValidator{tag: "secondary-custom"}
}

type echoConfigOverrideValidator struct {
	Component
}

func (this *echoConfigOverrideValidator) EchoConfig(cfg *echo.Config) {
	cfg.Validator = &customEchoValidator{tag: "override-config"}
}

var _ = Describe("Echo Validator Auto-Wiring", func() {
	BeforeEach(func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"secondary": map[string]any{
					"address": ":0",
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())
	})

	It("registers default go-playground validator fallback on primary and secondary servers", func() {
		AddBeamFor(&validatorController{})
		AddBeamFor(&secondaryValidatorController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*validatorController]())
		Expect(err).NotTo(HaveOccurred())
		Expect(app.Validator).NotTo(BeNil())

		req := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"bad"}`))
		req.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusBadRequest))

		reqOK := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"a@b.com"}`))
		reqOK.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		recOK := httptest.NewRecorder()
		app.ServeHTTP(recOK, reqOK)
		Expect(recOK.Code).To(Equal(http.StatusOK))

		// Secondary server inherits primary validator when no server-specific validator is set.
		secApp, err := provider.Provide(reflect.TypeFor[*secondaryValidatorController]())
		Expect(err).NotTo(HaveOccurred())
		Expect(secApp.Validator).NotTo(BeNil())
	})

	It("replaces default validator with rays/pkg/i18n MessageSourceValidator and supports TranslateValidationErrors", func() {
		AddBeamFor(&i18nValidatorConfig{})
		AddBeamFor(&validatorController{})
		AddBeamFor(&secondaryValidatorController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*validatorController]())
		Expect(err).NotTo(HaveOccurred())

		msv := GetBeamScopedInstance[*DefaultMessageSourceValidator]()
		Expect(app.Validator).To(BeIdenticalTo(msv))

		valErr := app.Validator.Validate(&validatedPayload{Email: "not-an-email"})
		Expect(valErr).To(HaveOccurred())
		vErrs, ok := errors.AsType[validator.ValidationErrors](valErr)
		Expect(ok).To(BeTrue())
		translated := msv.TranslateValidationErrors(vErrs)
		Expect(translated).NotTo(BeEmpty())

		// Secondary server also receives the MessageSourceValidator.
		secApp, err := provider.Provide(reflect.TypeFor[*secondaryValidatorController]())
		Expect(err).NotTo(HaveOccurred())
		Expect(secApp.Validator).To(BeIdenticalTo(msv))
	})

	It("supports per-EchoServer validators, retains primary fallback when only secondary is registered, and honors EchoConfig overrides", func() {
		// When only a secondary validator Beam is registered, primary still retains the fallback validator.
		AddBeamFor(&customValidatorConfig{})
		AddBeamFor(&validatorController{})
		AddBeamFor(&secondaryValidatorController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		appFallback, err := provider.Provide(reflect.TypeFor[*validatorController]())
		Expect(err).NotTo(HaveOccurred())
		Expect(appFallback.Validator).NotTo(BeNil())
		reqInvalid := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"bad"}`))
		reqInvalid.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		recInvalid := httptest.NewRecorder()
		appFallback.ServeHTTP(recInvalid, reqInvalid)
		Expect(recInvalid.Code).To(Equal(http.StatusBadRequest))

		reqValid := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"a@b.com"}`))
		reqValid.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		recValid := httptest.NewRecorder()
		appFallback.ServeHTTP(recValid, reqValid)
		Expect(recValid.Code).To(Equal(http.StatusOK))
		Expect(recValid.Body.String()).To(Equal("a@b.com"))

		secAppOnly, err := provider.Provide(reflect.TypeFor[*secondaryValidatorController]())
		Expect(err).NotTo(HaveOccurred())
		reqSecOnly := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"a@b.com"}`))
		reqSecOnly.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		recSecOnly := httptest.NewRecorder()
		secAppOnly.ServeHTTP(recSecOnly, reqSecOnly)
		Expect(recSecOnly.Body.String()).To(ContainSubstring("secondary-custom"))

		// EchoConfig override still takes precedence over fallback.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"secondary": map[string]any{"address": ":0"},
			},
		}, "rays.echo")).NotTo(HaveOccurred())
		AddBeamFor(&customValidatorConfig{})
		AddBeamFor(&echoConfigOverrideValidator{})
		AddBeamFor(&validatorController{})
		AddBeamFor(&secondaryValidatorController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider = GetBeamScopedInstance[EchoAppProvider]()

		// Primary server uses EchoConfig override.
		app, err := provider.Provide(reflect.TypeFor[*validatorController]())
		Expect(err).NotTo(HaveOccurred())
		req := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"a@b.com"}`))
		req.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Body.String()).To(ContainSubstring("override-config"))

		// Secondary server uses its dedicated EchoServer validator Beam.
		secApp, err := provider.Provide(reflect.TypeFor[*secondaryValidatorController]())
		Expect(err).NotTo(HaveOccurred())
		req2 := httptest.NewRequest(http.MethodPost, "/val/check", strings.NewReader(`{"email":"a@b.com"}`))
		req2.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		rec2 := httptest.NewRecorder()
		secApp.ServeHTTP(rec2, req2)
		Expect(rec2.Body.String()).To(ContainSubstring("secondary-custom"))
	})
})
