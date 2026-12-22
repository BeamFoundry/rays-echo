package middleware_test

import (
	"bytes"
	"compress/gzip"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing/fstest"
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type rateLimiterDefaultParent struct {
	Component
	RateLimiter
}

type requestLoggerDefaultParent struct {
	Component
	RequestLogger
}

type capturingLogger struct {
	Logging
	Component
	Primary
	lastMsg  string
	lastArgs []any
}

func (this *capturingLogger) Info(msg string, args ...any) {
	this.lastMsg = msg
	this.lastArgs = append([]any(nil), args...)
}

type requestLoggerCustomParent struct {
	Component
	RequestLogger
	loggedURI    string
	beforeCalled bool
}

func (this *requestLoggerCustomParent) RequestLoggerSkipper() echomw.Skipper {
	return func(c *echo.Context) bool { return c.Request().URL.Path == "/skip" }
}

func (this *requestLoggerCustomParent) RequestLoggerBeforeNextFunc() func(*echo.Context) {
	return func(_ *echo.Context) { this.beforeCalled = true }
}

func (this *requestLoggerCustomParent) RequestLoggerLogValuesFunc() func(*echo.Context, echomw.RequestLoggerValues) error {
	return func(_ *echo.Context, v echomw.RequestLoggerValues) error {
		this.loggedURI = v.URI
		return nil
	}
}

func (this *requestLoggerCustomParent) RequestLoggerConfig(cfg *echomw.RequestLoggerConfig) {
	cfg.LogURI = true
}

type recoverParent struct {
	Component
	Recover
}

func (this *recoverParent) RecoverSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *recoverParent) RecoverConfig(cfg *echomw.RecoverConfig) {
	cfg.DisablePrintStack = true
}

type corsParent struct {
	Component
	CORS
}

func (this *corsParent) CorsSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *corsParent) CorsAllowOriginFunc() func(*echo.Context, string) (string, bool, error) {
	return func(_ *echo.Context, origin string) (string, bool, error) {
		return origin, origin == "https://allowed.example", nil
	}
}

func (this *corsParent) CorsConfig(cfg *echomw.CORSConfig) {
	cfg.AllowMethods = []string{http.MethodGet, http.MethodPost}
}

type requestIDParent struct {
	Component
	RequestID
	capturedID string
}

func (this *requestIDParent) RequestIDSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *requestIDParent) RequestIDGenerator() func() string {
	return func() string { return "req-42" }
}

func (this *requestIDParent) RequestIDHandler() func(*echo.Context, string) {
	return func(_ *echo.Context, id string) { this.capturedID = id }
}

func (this *requestIDParent) RequestIDConfig(cfg *echomw.RequestIDConfig) {
	cfg.TargetHeader = echo.HeaderXRequestID
}

type secureParent struct {
	Component
	Secure
}

func (this *secureParent) SecureSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *secureParent) SecureConfig(cfg *echomw.SecureConfig) {
	cfg.XFrameOptions = "DENY"
}

type contextTimeoutParent struct {
	Component
	ContextTimeout
}

func (this *contextTimeoutParent) ContextTimeoutSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *contextTimeoutParent) ContextTimeoutErrorHandler() func(*echo.Context, error) error {
	return func(_ *echo.Context, err error) error { return err }
}

func (this *contextTimeoutParent) ContextTimeoutConfig(cfg *echomw.ContextTimeoutConfig) {
	cfg.Timeout = 50 * time.Millisecond
}

type gzipParent struct {
	Component
	Gzip
}

func (this *gzipParent) GzipSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *gzipParent) GzipConfig(cfg *echomw.GzipConfig) {
	cfg.Level = gzip.BestSpeed
}

type decompressParent struct {
	Component
	Decompress
}

func (this *decompressParent) DecompressSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *decompressParent) DecompressDecompressor() echomw.Decompressor {
	return &echomw.DefaultGzipDecompressPool{}
}

func (this *decompressParent) DecompressConfig(cfg *echomw.DecompressConfig) {
	cfg.MaxDecompressedSize = 1024 * 1024
}

type bodyLimitParent struct {
	Component
	BodyLimit
}

func (this *bodyLimitParent) BodyLimitSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *bodyLimitParent) BodyLimitConfig(cfg *echomw.BodyLimitConfig) {
	cfg.LimitBytes = 4
}

type bodyDumpParent struct {
	Component
	BodyDump
	reqDumped string
	resDumped string
}

func (this *bodyDumpParent) BodyDumpSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *bodyDumpParent) BodyDumpHandler() echomw.BodyDumpHandler {
	return func(_ *echo.Context, reqBody, resBody []byte, _ error) {
		this.reqDumped = string(reqBody)
		this.resDumped = string(resBody)
	}
}

func (this *bodyDumpParent) BodyDumpConfig(cfg *echomw.BodyDumpConfig) {
	cfg.MaxRequestBytes = 1024
}

type rateLimiterParent struct {
	Component
	RateLimiter
	beforeCalled bool
}

func (this *rateLimiterParent) RateLimiterSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *rateLimiterParent) RateLimiterBeforeFunc() echomw.BeforeFunc {
	return func(_ *echo.Context) { this.beforeCalled = true }
}

func (this *rateLimiterParent) RateLimiterIdentifierExtractor() echomw.Extractor {
	return func(c *echo.Context) (string, error) { return c.RealIP(), nil }
}

func (this *rateLimiterParent) RateLimiterStore() echomw.RateLimiterStore {
	return echomw.NewRateLimiterMemoryStore(100)
}

func (this *rateLimiterParent) RateLimiterErrorHandler() func(*echo.Context, error) error {
	return func(_ *echo.Context, err error) error { return err }
}

func (this *rateLimiterParent) RateLimiterDenyHandler() func(*echo.Context, string, error) error {
	return func(_ *echo.Context, _ string, err error) error { return err }
}

func (this *rateLimiterParent) RateLimiterConfig(_ *echomw.RateLimiterConfig) {}

type staticParent struct {
	Component
	Static
	fsys fs.FS
}

func (this *staticParent) StaticSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *staticParent) StaticFilesystem() fs.FS {
	return this.fsys
}

func (this *staticParent) StaticConfig(cfg *echomw.StaticConfig) {
	cfg.Index = "index.html"
}

type staticRootParent struct {
	Component
	Static
}

type rewriteParent struct {
	Component
	Rewrite
}

func (this *rewriteParent) RewriteSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *rewriteParent) RewriteConfig(cfg *echomw.RewriteConfig) {
	cfg.Rules = map[string]string{"/old": "/new"}
}

type redirectParent struct {
	Component
	Redirect
}

func (this *redirectParent) RedirectSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *redirectParent) RedirectConfig(cfg *echomw.RedirectConfig) {
	cfg.Code = http.StatusFound
}

type trailingSlashParent struct {
	Component
	AddTrailingSlash
	RemoveTrailingSlash
}

func (this *trailingSlashParent) AddTrailingSlashSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *trailingSlashParent) AddTrailingSlashConfig(cfg *echomw.AddTrailingSlashConfig) {
	cfg.RedirectCode = 0
}

func (this *trailingSlashParent) RemoveTrailingSlashSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *trailingSlashParent) RemoveTrailingSlashConfig(cfg *echomw.RemoveTrailingSlashConfig) {
	cfg.RedirectCode = 0
}

type methodOverrideParent struct {
	Component
	MethodOverride
}

func (this *methodOverrideParent) MethodOverrideSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *methodOverrideParent) MethodOverrideGetter() echomw.MethodOverrideGetter {
	return echomw.MethodFromHeader(echo.HeaderXHTTPMethodOverride)
}

func (this *methodOverrideParent) MethodOverrideConfig(_ *echomw.MethodOverrideConfig) {}

type proxyParent struct {
	Component
	Proxy
	target *url.URL
}

func (this *proxyParent) ProxySkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return false }
}

func (this *proxyParent) ProxyBalancer() echomw.ProxyBalancer {
	return echomw.NewRoundRobinBalancer([]*echomw.ProxyTarget{{URL: this.target}})
}

func (this *proxyParent) ProxyTransport() http.RoundTripper {
	return http.DefaultTransport
}

func (this *proxyParent) ProxyModifyResponse() func(*http.Response) error {
	return func(resp *http.Response) error {
		resp.Header.Set("X-Proxied", "true")
		return nil
	}
}

func (this *proxyParent) ProxyRetryFilter() func(*echo.Context, error) bool {
	return func(_ *echo.Context, _ error) bool { return false }
}

func (this *proxyParent) ProxyErrorHandler() func(*echo.Context, error) error {
	return func(_ *echo.Context, err error) error { return err }
}

func (this *proxyParent) ProxyConfig(cfg *echomw.ProxyConfig) {
	cfg.RetryCount = 0
}

var _ = Describe("Built-In Echo Middlewares", func() {
	It("configures and runs all built-in Echo v5 middlewares", func() {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, wErr := w.Write([]byte("proxied-body"))
			Expect(wErr).NotTo(HaveOccurred())
		}))
		defer upstream.Close()
		upstreamURL, err := url.Parse(upstream.URL)
		Expect(err).NotTo(HaveOccurred())

		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"requestLogger": map[string]any{
						"logLatency":  true,
						"logMethod":   true,
						"logURI":      true,
						"logStatus":   true,
						"logRemoteIP": true,
					},
					"recover": map[string]any{
						"stackSize":         4096,
						"disableStackAll":   false,
						"disablePrintStack": true,
					},
					"cors": map[string]any{
						"allowOrigins": []any{"*"},
					},
					"requestID": map[string]any{
						"targetHeader": "X-Request-Id",
					},
					"secure": map[string]any{
						"xssProtection":      "1; mode=block",
						"contentTypeNosniff": "nosniff",
						"xFrameOptions":      "SAMEORIGIN",
					},
					"contextTimeout": map[string]any{
						"timeout": "0s",
					},
					"gzip": map[string]any{
						"level":     -1,
						"minLength": 0,
					},
					"decompress": map[string]any{
						"maxDecompressedSize": 1048576,
					},
					"bodyLimit": map[string]any{
						"limitBytes": 0,
					},
					"bodyDump": map[string]any{
						"maxRequestBytes":  1024,
						"maxResponseBytes": 1024,
					},
					"rateLimiter": map[string]any{
						"rate":      10,
						"burst":     20,
						"expiresIn": "1m",
					},
					"static": map[string]any{
						"root":  "",
						"index": "index.html",
					},
					"rewrite": map[string]any{},
					"redirect": map[string]any{
						"mode": "HTTPS",
						"code": 0,
					},
					"addTrailingSlash": map[string]any{
						"redirectCode": 0,
					},
					"removeTrailingSlash": map[string]any{
						"redirectCode": 0,
					},
					"methodOverride": map[string]any{
						"header": "X-HTTP-Method-Override",
					},
					"proxy": map[string]any{
						"contextKey": "target",
					},
				},
				"secondary": map[string]any{
					"static": map[string]any{
						"root": "sub",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		memFS := fstest.MapFS{
			"index.html": {Data: []byte("static-hello")},
		}

		AddBeamFor(&requestLoggerDefaultParent{})
		AddBeamFor(&requestLoggerCustomParent{})
		AddBeamFor(&recoverParent{})
		AddBeamFor(&corsParent{})
		AddBeamFor(&requestIDParent{})
		AddBeamFor(&secureParent{})
		AddBeamFor(&contextTimeoutParent{})
		AddBeamFor(&gzipParent{})
		AddBeamFor(&decompressParent{})
		AddBeamFor(&bodyLimitParent{})
		AddBeamFor(&bodyDumpParent{})
		AddBeamFor(&rateLimiterParent{})
		AddBeamFor(&staticParent{fsys: memFS})
		AddBeamFor(&staticRootParent{})
		AddBeamFor(&rewriteParent{})
		AddBeamFor(&redirectParent{})
		AddBeamFor(&trailingSlashParent{})
		AddBeamFor(&methodOverrideParent{})
		AddBeamFor(&proxyParent{target: upstreamURL})

		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		// 1. RequestLogger (default + custom)
		eLog := echo.New()
		eLog.Use(GetBeamScopedInstance[*requestLoggerDefaultParent]().Handler())
		customLog := GetBeamScopedInstance[*requestLoggerCustomParent]()
		eLog.Use(customLog.Handler())
		eLog.GET("/hello", func(c *echo.Context) error { return c.String(http.StatusOK, "hi") })
		rec := httptest.NewRecorder()
		eLog.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/hello", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(customLog.beforeCalled).To(BeTrue())
		Expect(customLog.loggedURI).To(Equal("/hello"))

		// 2. Recover
		eRec := echo.New()
		eRec.Use(GetBeamScopedInstance[*recoverParent]().Handler())
		eRec.GET("/panic", func(_ *echo.Context) error { panic("boom") })
		rec = httptest.NewRecorder()
		eRec.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusInternalServerError))

		// 3. CORS
		eCors := echo.New()
		eCors.Use(GetBeamScopedInstance[*corsParent]().Handler())
		eCors.GET("/cors", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
		req := httptest.NewRequest(http.MethodGet, "/cors", http.NoBody)
		req.Header.Set("Origin", "https://allowed.example")
		rec = httptest.NewRecorder()
		eCors.ServeHTTP(rec, req)
		Expect(rec.Header().Get("Access-Control-Allow-Origin")).To(Equal("https://allowed.example"))

		// 4. RequestID
		ridParent := GetBeamScopedInstance[*requestIDParent]()
		eRID := echo.New()
		eRID.Use(ridParent.Handler())
		eRID.GET("/rid", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
		rec = httptest.NewRecorder()
		eRID.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rid", http.NoBody))
		Expect(ridParent.capturedID).To(Equal("req-42"))
		Expect(rec.Header().Get(echo.HeaderXRequestID)).To(Equal("req-42"))

		// 5. Secure
		eSec := echo.New()
		eSec.Use(GetBeamScopedInstance[*secureParent]().Handler())
		eSec.GET("/sec", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
		rec = httptest.NewRecorder()
		eSec.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sec", http.NoBody))
		Expect(rec.Header().Get("X-Frame-Options")).To(Equal("DENY"))

		// 6. ContextTimeout
		eTO := echo.New()
		eTO.Use(GetBeamScopedInstance[*contextTimeoutParent]().Handler())
		eTO.GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "fast") })
		rec = httptest.NewRecorder()
		eTO.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ok", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))

		// 7. Gzip
		eGz := echo.New()
		eGz.Use(GetBeamScopedInstance[*gzipParent]().Handler())
		eGz.GET("/gz", func(c *echo.Context) error { return c.String(http.StatusOK, "compressible-text") })
		req = httptest.NewRequest(http.MethodGet, "/gz", http.NoBody)
		req.Header.Set("Accept-Encoding", "gzip")
		rec = httptest.NewRecorder()
		eGz.ServeHTTP(rec, req)
		Expect(rec.Header().Get("Content-Encoding")).To(Equal("gzip"))

		// 8. Decompress
		var gzBuf bytes.Buffer
		gzw := gzip.NewWriter(&gzBuf)
		_, gzErr := gzw.Write([]byte("decompressed"))
		Expect(gzErr).NotTo(HaveOccurred())
		Expect(gzw.Close()).NotTo(HaveOccurred())
		eDec := echo.New()
		eDec.Use(GetBeamScopedInstance[*decompressParent]().Handler())
		eDec.POST("/dec", func(c *echo.Context) error {
			var out bytes.Buffer
			_, rErr := out.ReadFrom(c.Request().Body)
			Expect(rErr).NotTo(HaveOccurred())
			return c.String(http.StatusOK, out.String())
		})
		req = httptest.NewRequest(http.MethodPost, "/dec", &gzBuf)
		req.Header.Set("Content-Encoding", "gzip")
		rec = httptest.NewRecorder()
		eDec.ServeHTTP(rec, req)
		Expect(rec.Body.String()).To(Equal("decompressed"))

		// 9. BodyLimit
		eLim := echo.New()
		eLim.Use(GetBeamScopedInstance[*bodyLimitParent]().Handler())
		eLim.POST("/lim", func(c *echo.Context) error {
			var out bytes.Buffer
			if _, rErr := out.ReadFrom(c.Request().Body); rErr != nil {
				return echo.NewHTTPError(http.StatusRequestEntityTooLarge, rErr.Error())
			}
			return c.NoContent(http.StatusOK)
		})
		rec = httptest.NewRecorder()
		eLim.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/lim", strings.NewReader("123456789")))
		Expect(rec.Code).To(Equal(http.StatusRequestEntityTooLarge))

		// 10. BodyDump
		bdParent := GetBeamScopedInstance[*bodyDumpParent]()
		eBD := echo.New()
		eBD.Use(bdParent.Handler())
		eBD.POST("/dump", func(c *echo.Context) error { return c.String(http.StatusOK, "res-data") })
		rec = httptest.NewRecorder()
		eBD.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/dump", strings.NewReader("req-data")))
		Expect(bdParent.reqDumped).To(Equal("req-data"))
		Expect(bdParent.resDumped).To(Equal("res-data"))

		// 11. RateLimiter
		rlParent := GetBeamScopedInstance[*rateLimiterParent]()
		eRL := echo.New()
		eRL.Use(rlParent.Handler())
		eRL.GET("/rl", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })
		rec = httptest.NewRecorder()
		eRL.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/rl", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rlParent.beforeCalled).To(BeTrue())

		// 12. Static (custom FS + non-empty root path)
		eSt := echo.New()
		eSt.Use(GetBeamScopedInstance[*staticParent]().Handler())
		rec = httptest.NewRecorder()
		eSt.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("static-hello"))

		// 13. Rewrite (EchoPreHandler)
		rwParent := GetBeamScopedInstance[*rewriteParent]()
		rwParent.PreRouting()
		eRW := echo.New()
		eRW.Pre(rwParent.Handler())
		eRW.GET("/new", func(c *echo.Context) error { return c.String(http.StatusOK, "rewritten") })
		rec = httptest.NewRecorder()
		eRW.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/old", http.NoBody))
		Expect(rec.Body.String()).To(Equal("rewritten"))

		// 14. Trailing slash (AddTrailingSlash & RemoveTrailingSlash)
		tsParent := GetBeamScopedInstance[*trailingSlashParent]()
		tsParent.AddTrailingSlash.PreRouting()
		tsParent.RemoveTrailingSlash.PreRouting()
		eAdd := echo.New()
		eAdd.Pre(tsParent.AddTrailingSlash.Handler())
		eAdd.GET("/slash/", func(c *echo.Context) error { return c.String(http.StatusOK, "added") })
		rec = httptest.NewRecorder()
		eAdd.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/slash", http.NoBody))
		Expect(rec.Body.String()).To(Equal("added"))

		eRem := echo.New()
		eRem.Pre(tsParent.RemoveTrailingSlash.Handler())
		eRem.GET("/noslash", func(c *echo.Context) error { return c.String(http.StatusOK, "removed") })
		rec = httptest.NewRecorder()
		eRem.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/noslash/", http.NoBody))
		Expect(rec.Body.String()).To(Equal("removed"))

		// 15. MethodOverride
		moParent := GetBeamScopedInstance[*methodOverrideParent]()
		moParent.PreRouting()
		eMO := echo.New()
		eMO.Pre(moParent.Handler())
		eMO.DELETE("/item", func(c *echo.Context) error { return c.String(http.StatusOK, "deleted") })
		req = httptest.NewRequest(http.MethodPost, "/item", http.NoBody)
		req.Header.Set(echo.HeaderXHTTPMethodOverride, http.MethodDelete)
		rec = httptest.NewRecorder()
		eMO.ServeHTTP(rec, req)
		Expect(rec.Body.String()).To(Equal("deleted"))

		// 16. Proxy
		ePrx := echo.New()
		ePrx.Use(GetBeamScopedInstance[*proxyParent]().Handler())
		rec = httptest.NewRecorder()
		ePrx.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/anything", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("proxied-body"))
		Expect(rec.Header().Get("X-Proxied")).To(Equal("true"))
	})

	It("supports all Redirect modes and Static non-empty root", func() {
		modes := []string{"HTTPS", "HTTPSWWW", "HTTPSNonWWW", "WWW", "NonWWW"}
		for _, mode := range modes {
			GetContainer().Reset()
			Expect(GetContainer().LoadConfigAt(map[string]any{
				"primary": "memory",
				"memory": map[string]any{
					"primary": map[string]any{"gcInterval": "0s", "path": "/", "maxAge": 1800, "httpOnly": true, "sameSite": "Lax"},
				},
			}, "rays.echo.sessions")).NotTo(HaveOccurred())
			Expect(GetContainer().LoadConfigAt(map[string]any{
				"servers": map[string]any{
					"primary": map[string]any{
						"redirect": map[string]any{
							"mode": mode,
							"code": http.StatusMovedPermanently,
						},
						"static": map[string]any{
							"root": "testdata",
						},
					},
				},
			}, "rays.echo")).NotTo(HaveOccurred())

			AddBeamFor(&redirectParent{})
			AddBeamFor(&staticRootParent{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

			rdParent := GetBeamScopedInstance[*redirectParent]()
			rdParent.PreRouting()
			Expect(rdParent.Handler()).NotTo(BeNil())

			stParent := GetBeamScopedInstance[*staticRootParent]()
			Expect(stParent.Handler()).NotTo(BeNil())
		}
	})

	It("emits all enabled RequestLogger configuration fields in the default callback", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"requestLogger": map[string]any{
						"handleError":      false,
						"logLatency":       true,
						"logProtocol":      true,
						"logRemoteIP":      true,
						"logHost":          true,
						"logMethod":        true,
						"logURI":           true,
						"logURIPath":       true,
						"logRoutePath":     true,
						"logRequestID":     true,
						"logReferer":       true,
						"logUserAgent":     true,
						"logStatus":        true,
						"logContentLength": true,
						"logResponseSize":  true,
						"logHeaders":       []any{"X-Custom"},
						"logQueryParams":   []any{"q"},
						"logFormValues":    []any{"f"},
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&capturingLogger{})
		AddBeamFor(&requestLoggerDefaultParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		logger := GetBeamScopedInstance[*capturingLogger]()
		rl := GetBeamScopedInstance[*requestLoggerDefaultParent]()

		e := echo.New()
		e.Use(rl.Handler())
		e.POST("/items/:id", func(_ *echo.Context) error {
			return echo.NewHTTPError(http.StatusBadRequest, "bad item")
		})

		req := httptest.NewRequest(http.MethodPost, "/items/42?q=search", strings.NewReader("f=val"))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
		req.Header.Set(echo.HeaderXRequestID, "req-xyz")
		req.Header.Set("Referer", "https://ref.example")
		req.Header.Set("User-Agent", "rays-test")
		req.Header.Set("X-Custom", "hdr-val")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		Expect(logger.lastMsg).To(Equal("HTTP request"))
		logged := map[string]any{}
		for i := 0; i+1 < len(logger.lastArgs); i += 2 {
			logged[logger.lastArgs[i].(string)] = logger.lastArgs[i+1]
		}
		Expect(logged).To(HaveKeyWithValue("method", http.MethodPost))
		Expect(logged).To(HaveKeyWithValue("uri", "/items/42?q=search"))
		Expect(logged).To(HaveKeyWithValue("uri_path", "/items/42"))
		Expect(logged).To(HaveKeyWithValue("route_path", "/items/:id"))
		Expect(logged).To(HaveKeyWithValue("status", http.StatusBadRequest))
		Expect(logged).To(HaveKeyWithValue("request_id", "req-xyz"))
		Expect(logged).To(HaveKeyWithValue("referer", "https://ref.example"))
		Expect(logged).To(HaveKeyWithValue("user_agent", "rays-test"))
		Expect(logged).To(HaveKey("latency"))
		Expect(logged).To(HaveKey("protocol"))
		Expect(logged).To(HaveKey("remote_ip"))
		Expect(logged).To(HaveKey("host"))
		Expect(logged).To(HaveKey("content_length"))
		Expect(logged).To(HaveKey("response_size"))
		Expect(logged).To(HaveKey("headers"))
		Expect(logged).To(HaveKey("query_params"))
		Expect(logged).To(HaveKey("form_values"))
		Expect(logged).To(HaveKey("error"))
	})

	It("rejects zero RateLimiter rate when no custom store is provided", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"rateLimiter": map[string]any{
						"rate":      0,
						"burst":     0,
						"expiresIn": "1m",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&rateLimiterDefaultParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(MatchError(ContainSubstring("InvalidRateLimiterConfig")))
	})
})
