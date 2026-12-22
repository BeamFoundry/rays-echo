package controllers_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"

	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type nonComparableErr struct {
	tags []string
}

func (e nonComparableErr) Error() string { return "non-comparable" }

type customIsErr struct {
	target error
}

func (e customIsErr) Error() string        { return "custom-is" }
func (e customIsErr) Is(target error) bool { return target == e.target }

type serverFallbackEchoConfig struct {
	Component
}

func (this *serverFallbackEchoConfig) EchoConfig(cfg *echo.Config) {
	cfg.HTTPErrorHandler = func(c *echo.Context, err error) {
		Expect(c.String(http.StatusTeapot, "server-fallback:"+err.Error())).NotTo(HaveOccurred())
	}
}

type failingCtrlMw struct{}

func (m *failingCtrlMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get("X-Ctrl-Mw-Err") == "1" {
				return errors.New("ctrl-mw-fail")
			}
			return next(c)
		}
	}
}

type failingMethodMw struct{}

func (m *failingMethodMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get("X-Method-Mw-Err") == "1" {
				return errors.New("method-mw-fail")
			}
			return next(c)
		}
	}
}

//nolint:govet // Test fixture struct embedding order defines middleware order.
type customErrorController struct {
	EchoController
	RequestMapping `Path:"/custom-err"`
	failingCtrlMw
}

func (this *customErrorController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		Expect(c.String(http.StatusBadGateway, "ctrl-err:"+err.Error())).NotTo(HaveOccurred())
	}
}

func (this *customErrorController) Fail(
	//nolint:govet // Anonymous annotation struct field order defines middleware order.
	_ struct {
		RequestMapping `Path:"/fail" Method:"GET"`
		failingMethodMw
	},
	c *echo.Context,
) error {
	if c.Request().Header.Get("X-OK") == "1" {
		return c.String(http.StatusOK, "ok")
	}
	return errors.New("endpoint-fail")
}

type nilErrorHandlerController struct {
	EchoController
	RequestMapping `Path:"/nil-err"`
}

func (this *nilErrorHandlerController) ErrorHandler() echo.HTTPErrorHandler {
	return nil
}

func (this *nilErrorHandlerController) Fail(
	_ struct {
		RequestMapping `Path:"/fail" Method:"GET"`
	},
	_ *echo.Context,
) error {
	return errors.New("nil-eh-fail")
}

type plainErrorController struct {
	EchoController
	RequestMapping `Path:"/plain-err"`
}

func (this *plainErrorController) Fail(
	_ struct {
		RequestMapping `Path:"/fail" Method:"GET"`
	},
	_ *echo.Context,
) error {
	return errors.New("plain-fail")
}

type methodlessScopeMw struct{}

func (m *methodlessScopeMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			switch c.Request().Header.Get("X-Mode") {
			case "pre-err":
				return errors.New("pre-next-err")
			case "pre-panic":
				panic("own-panic")
			default:
			}
			err := next(c)
			switch c.Request().Header.Get("X-Mode") {
			case "post-new-err":
				return errors.New("post-next-new-err")
			case "post-wrap-err":
				return fmt.Errorf("wrapped: %w", err)
			case "post-join-err":
				return errors.Join(errors.New("other"), err)
			case "post-join-unmatched":
				return errors.Join(errors.New("other-a"), errors.New("other-b"))
			case "post-custom-is":
				return customIsErr{target: err}
			default:
			}
			return err
		}
	}
}

//nolint:govet // Test fixture struct embedding order defines middleware order.
type methodlessErrorController struct {
	EchoController
	RequestMapping `Path:"/scoped-eh"`
	methodlessScopeMw
}

func (this *methodlessErrorController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		Expect(c.String(http.StatusServiceUnavailable, "methodless-eh:"+err.Error())).NotTo(HaveOccurred())
	}
}

type emptyMethodlessErrorController struct {
	EchoController
	RequestMapping `Path:"/empty-eh"`
}

func (this *emptyMethodlessErrorController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		Expect(c.String(http.StatusServiceUnavailable, "should-not-hijack:"+err.Error())).NotTo(HaveOccurred())
	}
}

type downstreamPlainController struct {
	EchoController
	RequestMapping `Path:"/scoped-eh/down"`
}

func (this *downstreamPlainController) Run(
	_ struct {
		RequestMapping `Path:"/run" Method:"GET"`
	},
	c *echo.Context,
) error {
	switch c.Request().Header.Get("X-Down") {
	case "err":
		return errors.New("down-err")
	case "noncomp":
		return nonComparableErr{tags: []string{"a"}}
	case "panic":
		panic("down-panic")
	case "noop":
		return nil
	default:
		return c.String(http.StatusOK, "down-ok")
	}
}

type downstreamCustomEHController struct {
	EchoController
	RequestMapping `Path:"/scoped-eh/own"`
}

func (this *downstreamCustomEHController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		Expect(c.String(http.StatusConflict, "down-own-eh:"+err.Error())).NotTo(HaveOccurred())
	}
}

func (this *downstreamCustomEHController) Fail(
	_ struct {
		RequestMapping `Path:"/fail" Method:"GET"`
	},
	_ *echo.Context,
) error {
	return errors.New("own-fail")
}

type panicRecoverMw struct{}

func (m *panicRecoverMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("recovered:%v", r)
				}
			}()
			return next(c)
		}
	}
}

//nolint:govet // Test fixture struct embedding order defines middleware order.
type panicCatchFilter struct {
	EchoPathFilter
	panicRecoverMw
}

var _ = Describe("Controller-Level EchoErrorHandler", func() {
	It("enforces 3-tier error handler precedence and methodless controller scoping", func() {
		AddBeamFor(&panicCatchFilter{})
		AddBeamFor(&serverFallbackEchoConfig{})
		AddBeamFor(&customErrorController{})
		AddBeamFor(&nilErrorHandlerController{})
		AddBeamFor(&plainErrorController{})
		AddBeamFor(&methodlessErrorController{})
		AddBeamFor(&emptyMethodlessErrorController{})
		AddBeamFor(&downstreamPlainController{})
		AddBeamFor(&downstreamCustomEHController{})

		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*customErrorController]())
		Expect(err).NotTo(HaveOccurred())

		// 1. Controller EchoErrorHandler handles endpoint, controller middleware, and method middleware errors.
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/custom-err/fail", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusBadGateway))
		Expect(rec.Body.String()).To(Equal("ctrl-err:endpoint-fail"))

		reqCtrlMw := httptest.NewRequest(http.MethodGet, "/custom-err/fail", http.NoBody)
		reqCtrlMw.Header.Set("X-Ctrl-Mw-Err", "1")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, reqCtrlMw)
		Expect(rec.Code).To(Equal(http.StatusBadGateway))
		Expect(rec.Body.String()).To(Equal("ctrl-err:ctrl-mw-fail"))

		reqMethodMw := httptest.NewRequest(http.MethodGet, "/custom-err/fail", http.NoBody)
		reqMethodMw.Header.Set("X-Method-Mw-Err", "1")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, reqMethodMw)
		Expect(rec.Code).To(Equal(http.StatusBadGateway))
		Expect(rec.Body.String()).To(Equal("ctrl-err:method-mw-fail"))

		// Success restores previous handler.
		reqOK := httptest.NewRequest(http.MethodGet, "/custom-err/fail", http.NoBody)
		reqOK.Header.Set("X-OK", "1")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, reqOK)
		Expect(rec.Code).To(Equal(http.StatusOK))

		// 2. Fallback to EchoConfig HTTPErrorHandler when ErrorHandler() is nil, not implemented, or 404.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nil-err/fail", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusTeapot))
		Expect(rec.Body.String()).To(Equal("server-fallback:nil-eh-fail"))

		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain-err/fail", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusTeapot))
		Expect(rec.Body.String()).To(Equal("server-fallback:plain-fail"))

		// Empty methodless controller does NOT hijack 404.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/empty-eh/missing", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusTeapot))
		Expect(rec.Body.String()).To(ContainSubstring("server-fallback:"))

		// 3. Methodless controller scoping.
		// Pre-next error -> methodless controller's EchoErrorHandler.
		req := httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody)
		req.Header.Set("X-Mode", "pre-err")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(rec.Body.String()).To(Equal("methodless-eh:pre-next-err"))

		// Pre-next panic -> recovered and handled by methodless EchoErrorHandler.
		req = httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody)
		req.Header.Set("X-Mode", "pre-panic")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(rec.Body.String()).To(Equal("methodless-eh:recovered:own-panic"))

		// Post-next brand-new error -> methodless EchoErrorHandler.
		req = httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody)
		req.Header.Set("X-Mode", "post-new-err")
		req.Header.Set("X-Down", "noop")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(rec.Body.String()).To(Equal("methodless-eh:post-next-new-err"))

		// Post-next unmatched errors.Join -> methodless EchoErrorHandler.
		req = httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody)
		req.Header.Set("X-Mode", "post-join-unmatched")
		req.Header.Set("X-Down", "err")
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusServiceUnavailable))
		Expect(rec.Body.String()).To(ContainSubstring("methodless-eh:"))

		// Downstream plain route success -> 200 OK.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))

		// Downstream plain route error (direct, non-comparable, wrapped, joined, custom Is) -> server fallback (NOT hijacked).
		for _, tc := range []struct {
			down string
			mode string
		}{
			{"err", ""},
			{"noncomp", ""},
			{"err", "post-wrap-err"},
			{"err", "post-join-err"},
			{"err", "post-custom-is"},
			{"panic", ""},
		} {
			r := httptest.NewRequest(http.MethodGet, "/scoped-eh/down/run", http.NoBody)
			r.Header.Set("X-Down", tc.down)
			if tc.mode != "" {
				r.Header.Set("X-Mode", tc.mode)
			}
			w := httptest.NewRecorder()
			app.ServeHTTP(w, r)
			Expect(w.Code).To(Equal(http.StatusTeapot), tc.down+"/"+tc.mode)
		}

		// Downstream controller with its own EchoErrorHandler keeps its own handler.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/scoped-eh/own/fail", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusConflict))
		Expect(rec.Body.String()).To(Equal("down-own-eh:own-fail"))

		// Unmatched 404 under /scoped-eh keeps server fallback.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/scoped-eh/does-not-exist", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusTeapot))
	})

	It("falls back to echo.DefaultHTTPErrorHandler when no EchoConfig HTTPErrorHandler is set", func() {
		AddBeamFor(&plainErrorController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*plainErrorController]())
		Expect(err).NotTo(HaveOccurred())

		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/plain-err/fail", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusInternalServerError))
	})
})
