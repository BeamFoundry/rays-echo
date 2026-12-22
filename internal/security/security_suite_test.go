package security_test

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"testing"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	. "github.com/BeamFoundry/rays-echo/internal/security"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays-echo/pkg/testing"
	_ "github.com/BeamFoundry/rays-web-security"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays-web-security/pkg/rememberme"
	. "github.com/BeamFoundry/rays-web-security/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/i18n"
	. "github.com/BeamFoundry/rays/pkg/i18n/locales"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestSecurity(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Internal/Security Suite")
}

type TestSecController struct {
	Controller
}

func (this *TestSecController) Home(
	_ struct {
		RequestMapping `Path:"/"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "Home")
}

func (this *TestSecController) User(
	_ struct {
		RequestMapping `Path:"/user"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "User")
}

func (this *TestSecController) Admin(
	_ struct {
		RequestMapping `Path:"/admin"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "Admin")
}

func (this *TestSecController) APIGet(
	_ struct {
		RequestMapping `Path:"/api/get"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "API GET")
}

func (this *TestSecController) APIPost(
	_ struct {
		RequestMapping `Path:"/api/post" Method:"POST"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "API POST")
}

func (this *TestSecController) APIPostNoCsrf(
	_ struct {
		RequestMapping `Path:"/api/nocsrf" Method:"POST"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "API POST")
}

type LocaleConfig struct {
	Configuration
	localeContextHolder    *ThreadLocaleContextHolder
	messageSource          *DefaultMessageSource
	messageSourceValidator *DefaultMessageSourceValidator
	defaultLocale          Locale
}

func (this LocaleConfig) New() *LocaleConfig {
	this.defaultLocale = Locales.EN
	this.localeContextHolder = ThreadLocaleContextHolder{}.New(this.defaultLocale)
	this.messageSource = DefaultMessageSource{}.New(this.defaultLocale)
	this.messageSourceValidator = DefaultMessageSourceValidator{}.New(this.localeContextHolder, this.messageSource)
	return &this
}

func (this *LocaleConfig) PostConstruct() Error {
	bundle := this.messageSource.DefaultMessageBundle()
	if err := bundle.LoadValidationTranslation(ValidationTranslations.EN); err != nil {
		return NewErrorFrom(err)
	}
	return nil
}

func (this *LocaleConfig) LocaleContextHolder() *ThreadLocaleContextHolder {
	return this.localeContextHolder
}

func (this *LocaleConfig) MessageSource() *DefaultMessageSource {
	return this.messageSource
}

func (this *LocaleConfig) MessageSourceValidator() *DefaultMessageSourceValidator {
	return this.messageSourceValidator
}

type TestAdminSecController struct {
	EchoController
	EchoServer `Name:"admin"`
}

func (this *TestAdminSecController) Dashboard(
	_ struct {
		RequestMapping `Path:"/dashboard" Method:"GET"`
	},
	c *echo.Context,
) error {
	sess, err := SessionFromContext(c)
	Expect(err).NotTo(HaveOccurred())
	sess.Values["visited"] = true
	MarkSessionDirty(c)
	return c.String(http.StatusOK, "admin-ok")
}

type TestAdminSecurityConfiguration struct {
	Configuration
}

func (this *TestAdminSecurityConfiguration) AdminHttpSecurity(
	_ struct {
		EchoServer `Name:"admin"`
	},
) *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AuthorizedHTTPRequests().
		Paths("/dashboard").PermitAll().
		And().AnyRequest().DenyAll().
		FormLogin().ViewName("testdata/views/login").
		And().Build()
}

type TestSecurityConfiguration struct {
	Configuration
	encoder             PasswordEncoder                  `@:"Inject"`
	securityMiddlewares Foundry[*EchoSecurityAppHandler] `@:"Inject"`
}

func (this *TestSecurityConfiguration) PostConstruct() Error {
	ctx := context.Background()
	ctx = context.WithValue(ctx, PrototypeContextProxyType, this)
	_, err := this.securityMiddlewares.Forge(ctx)
	Expect(err).To(HaveOccurred())
	return nil
}

func (this *TestSecurityConfiguration) UserDetailsService() UserDetailsService {
	userDetailsService := InMemoryUserDetailsManager{}.New(this.encoder)
	userDetailsService.NewUser().
		WithUsername("user").
		WithPassword("user").
		WithAuthorities([]GrantedAuthority{Authority("ROLE_USER")}).Build()
	userDetailsService.NewUser().
		WithUsername("admin").
		WithPassword("admin").
		WithAuthorities([]GrantedAuthority{Authority("ROLE_ADMIN")}).Build()
	return userDetailsService
}

func (this *TestSecurityConfiguration) BasicAuth() *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		Match("/api/get", "/api/post").
		AnyRequest().HasAuthority("ROLE_ADMIN").
		Basic().
		Build()
}

func (this *TestSecurityConfiguration) BasicAuthNoCsrf() *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		Match("/api/nocsrf").
		AnyRequest().HasAuthority("ROLE_ADMIN").
		Csrf().Disable().
		Basic().
		Build()
}

func (this *TestSecurityConfiguration) HttpSecurity(
	that struct {
		rememberme RememberMeService `@:"Inject"`
	},
) *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AuthorizedHTTPRequests().
		Paths("/", "/login", "/logout").PermitAll().
		Paths("/user").HasAuthority("ROLE_USER").
		Paths("/admin").HasAuthority("ROLE_ADMIN").
		And().AnyRequest().DenyAll().
		FormLogin().ViewName("testdata/views/login").
		And().RememberMe(that.rememberme).
		Build()
}

func (this *TestSecurityConfiguration) RememberMe(
	that struct {
		userDetailsService UserDetailsService `@:"Inject"`
	},
) RememberMeService {
	return TokenBasedRememberMeService{}.New("secret", that.userDetailsService)
}

type TestSecurityAppHandlerMdw struct {
	Component
	sessionCalled bool
	csrfCalled    bool
}

func (t *TestSecurityAppHandlerMdw) SessionSecurityConfig(_ string, _ *SessionMiddlewareConfig) {
	t.sessionCalled = true
}

func (t *TestSecurityAppHandlerMdw) CsrfSecurityConfig(_ string, _ *echomw.CSRFConfig) {
	t.csrfCalled = true
}

var (
	_ CsrfSecurityConfig    = &TestSecurityAppHandlerMdw{}
	_ SessionSecurityConfig = &TestSecurityAppHandlerMdw{}
)

var _ = Describe("EchoSecurityAppHandler", func() {
	setAuth := func(req *http.Request) {
		req.SetBasicAuth("admin", "admin")
	}

	runSecuritySuite := func(withLocale bool) {
		BeforeEach(func() {
			AddBeamFor(&TestSecurityAppConfigCustomizer{})
			AddBeamFor(&TestSecurityAppHandlers{})
			AddBeamFor(&TestSecurityPathAppHandlers{})
			AddBeamFor(&TestSecurityConfiguration{})
			AddBeamFor(&TestSecController{})
			AddBeamFor(&TestSecurityAppHandlerMdw{})
			if withLocale {
				AddBeamFor(&LocaleConfig{})
			}
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())
		})

		It("enforces BasicAuth, CSRF, FormLogin, RememberMe, session refresh, and logout", func() {
			mdwCfg := GetBeamScopedInstance[*TestSecurityAppHandlerMdw]()
			Expect(mdwCfg.sessionCalled).To(BeTrue())
			Expect(mdwCfg.csrfCalled).To(BeTrue())

			provider := GetBeamScopedInstance[EchoAppProvider]()
			app, err := provider.Provide(reflect.TypeFor[*TestSecController]())
			Expect(err).NotTo(HaveOccurred())
			client := TestClient{}.New(app)

			// Public home page.
			resp := client.GET("/")
			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			body, rErr := io.ReadAll(resp.Body)
			Expect(rErr).NotTo(HaveOccurred())
			Expect(string(body)).To(Equal("Home"))

			// BasicAuth without credentials -> 401.
			Expect(client.GET("/api/get").StatusCode).To(Equal(http.StatusUnauthorized))
			// BasicAuth with admin credentials -> 200.
			Expect(client.GET("/api/get", setAuth).StatusCode).To(Equal(http.StatusOK))
			// BasicAuth POST without CSRF -> 403.
			Expect(client.POST("/api/post", url.Values{}, setAuth).StatusCode).To(Equal(http.StatusForbidden))
			// BasicAuth POST with CSRF disabled -> 200.
			Expect(client.POST("/api/nocsrf", url.Values{}, setAuth).StatusCode).To(Equal(http.StatusOK))

			// Protected route redirects to /login.
			resp = client.GET("/user")
			Expect(resp.StatusCode).To(Equal(http.StatusFound))
			Expect(resp.Header.Get("Location")).To(Equal("/login"))

			// GET /login renders login view with CSRF token & sets CSRF cookie.
			resp = client.GET("/login")
			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			loginBody, rErr := io.ReadAll(resp.Body)
			Expect(rErr).NotTo(HaveOccurred())
			csrfToken := client.GetCookieValue(CsrfCookieName)
			Expect(csrfToken).NotTo(BeEmpty())
			Expect(string(loginBody)).To(ContainSubstring(csrfToken))

			// POST /login with missing fields re-renders login form (200 OK).
			resp = client.POST("/login", url.Values{"_csrf": {csrfToken}})
			Expect(resp.StatusCode).To(Equal(http.StatusOK))

			// POST /login with invalid credentials re-renders login form (200 OK).
			resp = client.POST("/login", url.Values{
				"_csrf":    {csrfToken},
				"username": {"user"},
				"password": {"wrong"},
			})
			Expect(resp.StatusCode).To(Equal(http.StatusOK))

			// POST /login with valid credentials + remember-me succeeds and refreshes session.
			resp = client.POST("/login", url.Values{
				"_csrf":       {csrfToken},
				"username":    {"user"},
				"password":    {"user"},
				"remember-me": {"on"},
			})
			Expect(resp.StatusCode).To(Equal(http.StatusFound))
			Expect(resp.Header.Get("Location")).To(Equal("/user"))

			// Authenticated user can access /user, denied on /admin.
			Expect(client.GET("/user").StatusCode).To(Equal(http.StatusOK))
			Expect(client.GET("/admin").StatusCode).To(Equal(http.StatusForbidden))

			// Logout clears session and redirects to /.
			resp = client.GET("/logout")
			Expect(resp.StatusCode).To(Equal(http.StatusFound))
			Expect(resp.Header.Get("Location")).To(Equal("/"))
			Expect(client.GET("/user").StatusCode).To(Equal(http.StatusFound))
		})
	}

	Context("Without Locale", func() {
		runSecuritySuite(false)
	})

	Context("With Locale MessageSourceValidator", func() {
		runSecuritySuite(true)
	})

	It("resolves per-server session and CSRF YAML settings for secondary HttpSecurity servers", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"admin": map[string]any{
					"address": ":0",
					"session": map[string]any{
						"store":      "memory:admin",
						"cookieName": "admin_sid",
					},
					"csrf": map[string]any{
						"cookieName": "_admin_csrf",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&TestAdminSecController{})
		AddBeamFor(&TestAdminSecurityConfiguration{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		adminApp, err := provider.Provide(reflect.TypeFor[*TestAdminSecController]())
		Expect(err).NotTo(HaveOccurred())

		client := TestClient{}.New(adminApp)
		resp := client.GET("/dashboard")
		Expect(resp.StatusCode).To(Equal(http.StatusOK))
		Expect(client.GetCookieValue("_admin_csrf")).NotTo(BeEmpty())
		Expect(client.GetCookieValue("admin_sid")).NotTo(BeEmpty())
	})
})
