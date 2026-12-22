package controllers_test

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"time"

	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	"github.com/BeamFoundry/rays-echo/internal/controllers"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/middleware"
	_ "github.com/BeamFoundry/rays-web-security"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type HeaderMw struct {
	key string
	val string
}

func (m *HeaderMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			k := m.key
			if k == "" {
				k = "X-Header-Mw"
			}
			v := m.val
			if v == "" {
				v = "1"
			}
			c.Response().Header().Set(k, v)
			return next(c)
		}
	}
}

type SecondHeaderMw struct{}

func (m *SecondHeaderMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Second-Mw", "2")
			return next(c)
		}
	}
}

type netHTTPFilterMw struct{}

func (m *netHTTPFilterMw) Filter(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-HTTP-Filter", "wrapped")
		next.ServeHTTP(w, r)
	})
}

type preRouteMw struct{}

func (m *preRouteMw) PreRouting() {}

func (m *preRouteMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().URL.Path == "/pre-alias" {
				c.Request().URL.Path = "/all/canonical"
			}
			return next(c)
		}
	}
}

type txCtxKey struct{}

type PreTxMw struct{}

func (m *PreTxMw) PreTxBinding() {}

func (m *PreTxMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx := context.WithValue(c.Request().Context(), txCtxKey{}, "enriched")
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

//nolint:govet // Test fixture struct embedding order matters for middleware registration.
type globalPreAndUseFilter struct {
	EchoPathFilter
	preRouteMw
	netHTTPFilterMw
}

type rootPrefixPathFilter struct {
	EchoPathFilter
	RequestMapping `Path:"/"`
	HeaderMw
}

type valueHTTPHandler struct{}

func (valueHTTPHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_, err := w.Write([]byte("valuehandler"))
	Expect(err).NotTo(HaveOccurred())
}

type emptyNameEchoServerController struct {
	EchoController
	EchoServer     `Name:""`
	RequestMapping `Path:"/emptyname"`
}

func (this *emptyNameEchoServerController) PlainHTTP(w http.ResponseWriter, _ *http.Request) {
	_, err := w.Write([]byte("plainhttp"))
	Expect(err).NotTo(HaveOccurred())
}

func (this *emptyNameEchoServerController) ValueHandler(
	_ struct {
		RequestMapping `Path:"/valhandler" Method:"GET"`
	},
) http.Handler {
	return valueHTTPHandler{}
}

type badEchoServerTag struct {
	EchoServer `Unknown:"x"`
}

type stubBadBeam struct {
	Beam
}

func (stubBadBeam) AnnotatedType() reflect.Type { return reflect.TypeFor[*badEchoServerTag]() }

type emptyPathFilter struct {
	EchoPathFilter
	RequestMapping `Path:"/empty-filter"`
}

type invalidMethodPathFilter struct {
	EchoPathFilter
	RequestMapping `Path:"/bad-filter" Method:"BOGUS"`
	HeaderMw
}

type scopedMethodHeaderMw struct{}

func (m *scopedMethodHeaderMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Scoped-Method-Mw", "post-only")
			return next(c)
		}
	}
}

type methodlessHeaderMw struct{}

func (m *methodlessHeaderMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Response().Header().Set("X-Methodless-Mw", "plain")
			return next(c)
		}
	}
}

type methodScopedPathFilter struct {
	scopedMethodHeaderMw
	EchoPathFilter
	RequestMapping `Path:"/scoped" Method:"POST"`
}

//nolint:govet // Test fixture struct embedding order matters for middleware registration.
type allMethodsController struct {
	EchoController
	RequestMapping `Path:"/all"`
	HeaderMw
	netHTTPFilterMw
	txMgr TransactionManager `@:"Inject"`
}

func (this *allMethodsController) Canonical(
	//nolint:govet // Anonymous annotation struct field order defines middleware order.
	_ struct {
		RequestMapping `Path:"/canonical" Method:"GET"`
		PreTxMw
		SecondHeaderMw
	},
	c *echo.Context,
) error {
	val, _ := this.txMgr.GetContext().Value(txCtxKey{}).(string)
	return c.String(http.StatusOK, "canonical:"+val)
}

func (this *allMethodsController) CanonicalVoid(
	_ struct {
		RequestMapping `Path:"/void" Method:"GET"`
		HeaderMw
	},
	c *echo.Context,
) {
	Expect(c.String(http.StatusOK, "void")).NotTo(HaveOccurred())
}

func (this *allMethodsController) HTTPFunc(
	_ struct {
		RequestMapping `Path:"/httpfunc" Method:"GET"`
	},
	w http.ResponseWriter,
	_ *http.Request,
) {
	_, err := w.Write([]byte("httpfunc"))
	Expect(err).NotTo(HaveOccurred())
}

func (this *allMethodsController) HTTPHandlerFunc(
	_ struct {
		RequestMapping `Path:"/httphandlerfunc" Method:"GET"`
	},
) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte("httphandlerfunc"))
		Expect(err).NotTo(HaveOccurred())
	}
}

func (this *allMethodsController) HTTPHandler(
	_ struct {
		RequestMapping `Path:"/httphandler" Method:"GET"`
	},
) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte("httphandler"))
		Expect(err).NotTo(HaveOccurred())
	})
}

func (this *allMethodsController) CanonicalFactory(
	_ struct {
		RequestMapping `Path:"/factory" Method:"ALL"`
	},
) echo.HandlerFunc {
	return func(c *echo.Context) error {
		return c.String(http.StatusOK, "factory:"+c.Request().Method)
	}
}

func (this *allMethodsController) CanonicalVoidFactory(
	_ struct {
		RequestMapping `Path:"/voidfactory" Method:"GET"`
	},
) func(*echo.Context) {
	return func(c *echo.Context) {
		Expect(c.String(http.StatusOK, "voidfactory")).NotTo(HaveOccurred())
	}
}

func (this *allMethodsController) HTTPFuncFactory(
	_ struct {
		RequestMapping `Path:"/httpfactory" Method:"GET"`
	},
) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) {
		_, err := w.Write([]byte("httpfactory"))
		Expect(err).NotTo(HaveOccurred())
	}
}

func (this *allMethodsController) NilFactory(
	_ struct {
		RequestMapping `Path:"/nilfactory" Method:"GET"`
	},
) echo.HandlerFunc {
	return nil
}

func (this *allMethodsController) BadMethod(
	_ struct {
		RequestMapping `Path:"/badmethod" Method:"INVALID"`
	},
	c *echo.Context,
) error {
	return c.NoContent(http.StatusOK)
}

func (this *allMethodsController) Unannotated(c *echo.Context) error {
	return c.String(http.StatusOK, "unannotated")
}

func (this *allMethodsController) Ignored(_ string, _ int) {}

type noPathController struct {
	EchoController
}

func (this *noPathController) WithPath(
	_ struct {
		RequestMapping `Path:"/scoped/hit" Method:"POST"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "hit")
}

func (this *noPathController) EmptyPathTag(
	_ struct {
		RequestMapping `Path:""`
	},
	c *echo.Context,
) error {
	return c.NoContent(http.StatusOK)
}

func (this *noPathController) NoMappingTag(c *echo.Context) error {
	return c.NoContent(http.StatusOK)
}

type emptyPathTagController struct {
	EchoController
	RequestMapping `Path:""`
}

func (this *emptyPathTagController) Hit(
	_ struct {
		RequestMapping `Path:"/empty-ctrl-hit" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "empty-ctrl")
}

type methodlessPlainController struct {
	methodlessHeaderMw
	EchoController
	RequestMapping `Path:"/plain-mid"`
}

type undefinedServerController struct {
	EchoController
	EchoServer     `Name:"missing"`
	RequestMapping `Path:"/x"`
}

type conflictingServerController struct {
	EchoController
	Server     `Name:"a"`
	EchoServer `Name:"b"`
}

type untaggedEchoServerController struct {
	EchoController
	EchoServer
	RequestMapping `Path:"/untagged"`
}

func (this *untaggedEchoServerController) Ping(c *echo.Context) error {
	return c.String(http.StatusOK, "ok")
}

type securitySkipFilter struct {
	EchoPathFilter
	middleware.BasicAuth
}

type securitySkipController struct {
	EchoController
	RequestMapping `Path:"/secskip"`
	middleware.BasicAuth
}

func (this *securitySkipController) Open(
	_ struct {
		RequestMapping `Path:"/open" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "open")
}

type permitAllSecConfig struct {
	Configuration
}

func (this *permitAllSecConfig) HttpSecurity(
	_ struct {
		EchoServer
	},
) *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AnyRequest().PermitAll().
		Build()
}

type tlsStartCustomizer struct {
	Component
	tlsCustomized bool
	startCalled   bool
}

func (this *tlsStartCustomizer) ProvideServerTLS() (*tls.Config, Error) {
	return &tls.Config{MinVersion: tls.VersionTLS12}, nil
}

func (this *tlsStartCustomizer) CustomizeServerTLS(cfg *tls.Config) Error {
	this.tlsCustomized = true
	cfg.MinVersion = tls.VersionTLS13
	return nil
}

func (this *tlsStartCustomizer) EchoStartConfig(cfg *echo.StartConfig) {
	this.startCalled = true
	cfg.HideBanner = true
	cfg.HidePort = true
}

type liveServerController struct {
	EchoController
	RequestMapping `Path:"/live"`
}

func (this *liveServerController) Ping(c *echo.Context) error {
	return c.String(http.StatusOK, "live")
}

type liveStartCustomizer struct {
	Component
	addrCh chan string
}

func (this *liveStartCustomizer) PostConstruct() Error {
	this.addrCh = make(chan string, 1)
	return nil
}

func (this *liveStartCustomizer) EchoStartConfig(cfg *echo.StartConfig) {
	cfg.HideBanner = true
	cfg.HidePort = true
	cfg.ListenerAddrFunc = func(addr net.Addr) {
		this.addrCh <- addr.String()
	}
}

type FailingMethodAnnotationMw struct{}

func (FailingMethodAnnotationMw) PostConstruct(_ any) Error {
	return NewError("MethodInitErr", "method annotation init failed")
}

func (FailingMethodAnnotationMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc { return next }
}

type failingMethodAnnotationController struct {
	EchoController
	RequestMapping `Path:"/fail-ann"`
}

func (this *failingMethodAnnotationController) Broken(
	_ struct {
		FailingMethodAnnotationMw
		RequestMapping `Path:"/hit" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.NoContent(http.StatusOK)
}

type embeddedValueType struct{}

func (embeddedValueType) PromotedValue(_ *echo.Context) error { return nil }

type valueReceiverController struct {
	embeddedValueType
	EchoController
	RequestMapping `Path:"/valrecv"`
}

func (valueReceiverController) ValuePing(
	_ struct {
		RequestMapping `Path:"/ping" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "val-pong")
}

type terminalPostSecMw struct {
	body string
}

func (m *terminalPostSecMw) PostSecurity() {}

func (m *terminalPostSecMw) Handler() echo.MiddlewareFunc {
	body := m.body
	if body == "" {
		body = "terminal"
	}
	return func(_ echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			return c.String(http.StatusOK, body)
		}
	}
}

type globalPostSecFilter struct {
	EchoPathFilter
	terminalPostSecMw
}

type scopedPostSecFilter struct {
	EchoPathFilter
	RequestMapping `Path:"/protected"`
	terminalPostSecMw
}

type denyProtectedSecConfig struct {
	Configuration
}

func (this *denyProtectedSecConfig) HttpSecurity(
	_ struct {
		EchoServer
	},
) *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AuthorizedHTTPRequests().
		Paths("/protected/**").DenyAll().
		And().AnyRequest().PermitAll().
		Build()
}

type overrideScopeController struct {
	EchoController
	RequestMapping `Path:"/override"`
	HeaderMw
}

func (this *overrideScopeController) PostConstruct() Error {
	this.HeaderMw = HeaderMw{key: "X-Scoped-Override", val: "ctrl"}
	return nil
}

func (this *overrideScopeController) Overridden(
	_ struct {
		RequestMapping `Path:"/custom" Method:"GET"`
		HeaderMw
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "custom")
}

func (this *overrideScopeController) Sibling(
	_ struct {
		RequestMapping `Path:"/sibling" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "sibling")
}

func (this *overrideScopeController) UnannotatedSibling(c *echo.Context) error {
	return c.String(http.StatusOK, "unannotated-sibling")
}

type scopedPreRouteMw struct{}

func (m *scopedPreRouteMw) PreRouting() {}

func (m *scopedPreRouteMw) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Request().URL.Path = "/override/sibling"
			return next(c)
		}
	}
}

type scopedPreRouteFilter struct {
	scopedPreRouteMw
	EchoPathFilter
	RequestMapping `Path:"/legacy"`
}

var _ = Describe("Echo Controllers, Path Filters & Lifecycle", func() {
	It("handles utils helpers (HasRequestMappingPath and CopyPrivateToPublic)", func() {
		Expect(controllers.HasRequestMappingPath(nil)).To(BeFalse())
		Expect(controllers.HasRequestMappingPath(&globalPreAndUseFilter{})).To(BeFalse())
		Expect(controllers.HasRequestMappingPath(&emptyPathFilter{})).To(BeTrue())

		type srcStruct struct {
			name   string
			ptr    *int
			nilPtr *int
			wrong  string
		}
		type dstStruct struct {
			Name   string
			Ptr    int
			NilPtr int
			Wrong  int
		}
		n := 42
		src := &srcStruct{name: "echo", ptr: &n, nilPtr: nil, wrong: "mismatch"}
		dst := &dstStruct{}
		controllers.CopyPrivateToPublic(src, dst)
		Expect(dst.Name).To(Equal("echo"))
		Expect(dst.Ptr).To(Equal(42))
		Expect(dst.NilPtr).To(Equal(0))
		Expect(dst.Wrong).To(Equal(0))
	})

	It("wires all controller method variants, path filters, pre-routing, wrap middleware, and pre-tx binding", func() {
		AddBeamFor(&globalPreAndUseFilter{})
		AddBeamFor(&rootPrefixPathFilter{})
		AddBeamFor(&emptyPathFilter{})
		AddBeamFor(&invalidMethodPathFilter{})
		AddBeamFor(&methodScopedPathFilter{})
		AddBeamFor(&allMethodsController{})
		AddBeamFor(&noPathController{})
		AddBeamFor(&emptyPathTagController{})
		AddBeamFor(&methodlessPlainController{})
		AddBeamFor(&untaggedEchoServerController{})
		AddBeamFor(&emptyNameEchoServerController{})

		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
		Expect(provider.HasApp("primary")).To(BeTrue())
		Expect(provider.HasApp("nope")).To(BeFalse())
		// Nil type resolves primary server.
		app, err := provider.Provide(nil)
		Expect(err).NotTo(HaveOccurred())

		// Invalid EchoServer tag triggers ParseForInterface error in resolveServerName & EchoServerEvaluator.
		_, err = provider.Provide(reflect.TypeFor[*badEchoServerTag]())
		Expect(err).To(HaveOccurred())
		_, err = (&controllers.EchoServerEvaluator{}).EvaluateBeamAttribute(stubBadBeam{})
		Expect(err).To(HaveOccurred())

		// Pre-routing filter rewrites /pre-alias -> /all/canonical, preTxMw enriches txMgr context.
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/pre-alias", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("canonical:enriched"))
		Expect(rec.Header().Get("X-HTTP-Filter")).To(Equal("wrapped"))
		Expect(rec.Header().Get("X-Second-Mw")).To(Equal("2"))

		// Void canonical + method override of controller middleware.
		rec = httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/all/void", http.NoBody))
		Expect(rec.Body.String()).To(Equal("void"))
		Expect(rec.Header().Get("X-Header-Mw")).To(Equal("1"))

		// Direct http.ResponseWriter / *http.Request, http.HandlerFunc, http.Handler, factories, unannotated fast path.
		for path, expected := range map[string]string{
			"/all/httpfunc":         "httpfunc",
			"/all/httphandlerfunc":  "httphandlerfunc",
			"/all/httphandler":      "httphandler",
			"/all/factory":          "factory:GET",
			"/all/voidfactory":      "voidfactory",
			"/all/httpfactory":      "httpfactory",
			"/all":                  "unannotated",
			"/empty-ctrl-hit":       "empty-ctrl",
			"/untagged":             "ok",
			"/emptyname":            "plainhttp",
			"/emptyname/valhandler": "valuehandler",
		} {
			r := httptest.NewRecorder()
			app.ServeHTTP(r, httptest.NewRequest(http.MethodGet, path, http.NoBody))
			Expect(r.Code).To(Equal(http.StatusOK), path)
			Expect(r.Body.String()).To(Equal(expected), path)
		}

		// Method-scoped path filter runs on POST /scoped/hit and skips GET /scoped/hit.
		recPost := httptest.NewRecorder()
		app.ServeHTTP(recPost, httptest.NewRequest(http.MethodPost, "/scoped/hit", http.NoBody))
		Expect(recPost.Code).To(Equal(http.StatusOK))
		Expect(recPost.Header().Get("X-Scoped-Method-Mw")).To(Equal("post-only"))

		// Non-POST request is skipped by methodScopedPathFilter (header must be absent).
		recGet := httptest.NewRecorder()
		app.ServeHTTP(recGet, httptest.NewRequest(http.MethodGet, "/scoped/hit", http.NoBody))
		Expect(recGet.Code).To(Equal(http.StatusMethodNotAllowed))
		Expect(recGet.Header().Get("X-Scoped-Method-Mw")).To(BeEmpty())

		// Methodless plain controller applies its distinct middleware to /plain-mid prefix.
		recPlain := httptest.NewRecorder()
		app.ServeHTTP(recPlain, httptest.NewRequest(http.MethodGet, "/plain-mid/anything", http.NoBody))
		Expect(recPlain.Header().Get("X-Methodless-Mw")).To(Equal("plain"))

		// Root prefix path filter test (matchPathPrefix "/").
		recRoot := httptest.NewRecorder()
		app.ServeHTTP(recRoot, httptest.NewRequest(http.MethodGet, "/plain-mid", http.NoBody))
		Expect(recRoot.Header().Get("X-Header-Mw")).To(Equal("1"))

		// Invalid server name returns InvalidServerName error.
		_, err = provider.Provide(reflect.TypeFor[*undefinedServerController]())
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("InvalidServerName"))
	})

	It("rejects undefined server on controller initialization and conflicting Server + EchoServer annotations", func() {
		AddBeamFor(&undefinedServerController{})
		GetContainer().EnableScanning()
		err := GetContainer().Initialize()
		Expect(err).To(HaveOccurred())
		Expect(err.Error()).To(ContainSubstring("InvalidServerName"))

		GetContainer().Reset()
		_, err = GetContainer().AddBeamFor(&conflictingServerController{})
		Expect(err).To(HaveOccurred())
	})

	It("skips SecurityEventFilter middlewares when HttpSecurity is active", func() {
		AddBeamFor(&permitAllSecConfig{})
		AddBeamFor(&securitySkipFilter{})
		AddBeamFor(&securitySkipController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*securitySkipController]())
		Expect(err).NotTo(HaveOccurred())

		// BasicAuth embedded on filter and controller is skipped because HttpSecurity is active.
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/secskip/open", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("open"))
	})

	It("applies EchoStartConfig TLS provider/customizer and runs + shuts down cleanly on ephemeral port", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"address": "127.0.0.1:0",
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&tlsStartCustomizer{})
		AddBeamFor(&liveServerController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		cfg := GetBeamScopedInstance[*controllers.EchoAppServerConfig]()
		startCfg := cfg.StartConfig("primary")
		Expect(startCfg.TLSConfig).NotTo(BeNil())
		Expect(startCfg.TLSConfig.MinVersion).To(Equal(uint16(tls.VersionTLS13)))
		tlsCust := GetBeamScopedInstance[*tlsStartCustomizer]()
		Expect(tlsCust.tlsCustomized).To(BeTrue())
		Expect(tlsCust.startCalled).To(BeTrue())

		// Now test real Run + Shutdown without TLS on 127.0.0.1:0.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"address": "127.0.0.1:0",
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())
		AddBeamFor(&liveStartCustomizer{})
		AddBeamFor(&liveServerController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
		liveCust := GetBeamScopedInstance[*liveStartCustomizer]()
		var wg sync.WaitGroup
		var shutdownOnce sync.Once
		stopServer := func() {
			shutdownOnce.Do(func() {
				Expect(provider.Shutdown()).To(Succeed())
				wg.Wait()
			})
		}
		DeferCleanup(stopServer)
		provider.Run(&wg)

		var addr string
		Eventually(liveCust.addrCh, 5*time.Second).Should(Receive(&addr))

		httpClient := &http.Client{Timeout: 5 * time.Second}
		resp, reqErr := httpClient.Get("http://" + addr + "/live")
		Expect(reqErr).NotTo(HaveOccurred())
		defer func() {
			Expect(resp.Body.Close()).To(Succeed())
		}()
		body, readErr := io.ReadAll(resp.Body)
		Expect(readErr).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusOK))
		Expect(string(body)).To(Equal("live"))

		stopServer()
	})

	It("supports value-receiver endpoints, propagates method annotation injection errors, and runs EchoPostSecurityHandler after HttpSecurity", func() {
		// Value-receiver endpoint method is discovered while promoted value methods are skipped.
		AddBeamFor(&valueReceiverController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*valueReceiverController]())
		Expect(err).NotTo(HaveOccurred())
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/valrecv/ping", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("val-pong"))

		// Method annotation injection failure aborts controller registration.
		GetContainer().Reset()
		AddBeamFor(&failingMethodAnnotationController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(MatchError(ContainSubstring("method annotation init failed")))

		// Terminal EchoPostSecurityHandler filters (global & path-scoped) run AFTER HttpSecurity.
		GetContainer().Reset()
		AddBeamFor(&denyProtectedSecConfig{})
		AddBeamFor(&scopedPostSecFilter{})
		AddBeamFor(&globalPostSecFilter{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider = GetBeamScopedInstance[EchoAppProvider]()
		secApp, err := provider.Provide(nil)
		Expect(err).NotTo(HaveOccurred())

		// Denied path must be blocked by HttpSecurity (401) before scopedPostSecFilter can answer 200.
		recDenied := httptest.NewRecorder()
		secApp.ServeHTTP(recDenied, httptest.NewRequest(http.MethodGet, "/protected/secret", http.NoBody))
		Expect(recDenied.Code).To(Equal(http.StatusUnauthorized))

		// Permitted path passes HttpSecurity and reaches globalPostSecFilter.
		recAllowed := httptest.NewRecorder()
		secApp.ServeHTTP(recAllowed, httptest.NewRequest(http.MethodGet, "/public", http.NoBody))
		Expect(recAllowed.Code).To(Equal(http.StatusOK))
		Expect(recAllowed.Body.String()).To(Equal("terminal"))
	})

	It("limits method middleware overrides to the overriding endpoint and runs scoped EchoPreHandler via Pre", func() {
		AddBeamFor(&overrideScopeController{})
		AddBeamFor(&scopedPreRouteFilter{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*overrideScopeController]())
		Expect(err).NotTo(HaveOccurred())

		// Overriding endpoint gets method middleware (default X-Header-Mw) instead of controller's X-Scoped-Override.
		recCustom := httptest.NewRecorder()
		app.ServeHTTP(recCustom, httptest.NewRequest(http.MethodGet, "/override/custom", http.NoBody))
		Expect(recCustom.Code).To(Equal(http.StatusOK))
		Expect(recCustom.Header().Get("X-Header-Mw")).To(Equal("1"))
		Expect(recCustom.Header().Get("X-Scoped-Override")).To(BeEmpty())

		// Sibling annotated endpoint keeps controller middleware.
		recSibling := httptest.NewRecorder()
		app.ServeHTTP(recSibling, httptest.NewRequest(http.MethodGet, "/override/sibling", http.NoBody))
		Expect(recSibling.Code).To(Equal(http.StatusOK))
		Expect(recSibling.Header().Get("X-Scoped-Override")).To(Equal("ctrl"))
		Expect(recSibling.Header().Get("X-Header-Mw")).To(BeEmpty())

		// Unannotated sibling endpoint keeps controller middleware.
		recUnann := httptest.NewRecorder()
		app.ServeHTTP(recUnann, httptest.NewRequest(http.MethodGet, "/override", http.NoBody))
		Expect(recUnann.Code).To(Equal(http.StatusOK))
		Expect(recUnann.Header().Get("X-Scoped-Override")).To(Equal("ctrl"))
		Expect(recUnann.Header().Get("X-Header-Mw")).To(BeEmpty())

		// Scoped EchoPreHandler rewrites /legacy/anything before routing to /override/sibling.
		recLegacy := httptest.NewRecorder()
		app.ServeHTTP(recLegacy, httptest.NewRequest(http.MethodGet, "/legacy/anything", http.NoBody))
		Expect(recLegacy.Code).To(Equal(http.StatusOK))
		Expect(recLegacy.Body.String()).To(Equal("sibling"))
		Expect(recLegacy.Header().Get("X-Scoped-Override")).To(Equal("ctrl"))
	})
})
