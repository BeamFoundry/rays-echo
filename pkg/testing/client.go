// Package testing provides an in-process HTTP test client, cookie jar, and security
// configuration fixtures for testing Rays Echo applications with Ginkgo and Gomega.
package testing

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/gomega"
)

// CsrfCookieName is the default CSRF cookie name used by Echo's CSRF middleware.
var CsrfCookieName = "_csrf"

// CookieJar tracks HTTP cookies across requests made by [TestClient].
type CookieJar struct {
	jar map[string]*http.Cookie
}

// New initializes a new empty [*CookieJar].
func (this CookieJar) New() *CookieJar {
	this.jar = map[string]*http.Cookie{}
	return &this
}

// ReadCookies records Set-Cookie headers from resp, deleting cookies with MaxAge < 0.
func (this *CookieJar) ReadCookies(resp *http.Response) {
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(this.jar, c.Name)
			continue
		}
		this.jar[c.Name] = c
	}
}

// WriteCookies attaches all stored cookies to req.
func (this *CookieJar) WriteCookies(req *http.Request) {
	for _, c := range this.jar {
		req.AddCookie(c)
	}
}

// GetValue returns the stored cookie value for name, or an empty string if absent.
func (this *CookieJar) GetValue(name string) string {
	if c, ok := this.jar[name]; ok {
		return c.Value
	}
	return ""
}

// RemoveCookie deletes the named cookie from the jar.
func (this *CookieJar) RemoveCookie(name string) {
	delete(this.jar, name)
}

// TestClient executes in-process HTTP requests against an [*echo.Echo] instance while
// maintaining cookies across requests.
type TestClient struct {
	cookieJar *CookieJar
	app       *echo.Echo
}

// New creates a new [*TestClient] targeting app.
func (this TestClient) New(app *echo.Echo) *TestClient {
	this.cookieJar = CookieJar{}.New()
	Expect(app).NotTo(BeNil())
	this.app = app
	return &this
}

// GET sends an HTTP GET request to uri, applying any optional request filters, and returns the response.
func (this *TestClient) GET(uri string, reqFilters ...func(*http.Request)) *http.Response {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://localhost"+uri, http.NoBody)
	this.cookieJar.WriteCookies(req)
	for _, f := range reqFilters {
		f(req)
	}
	rec := httptest.NewRecorder()
	this.app.ServeHTTP(rec, req)
	resp := rec.Result()
	this.cookieJar.ReadCookies(resp)
	GetLogger().Debug("GET "+uri, "Req", req, "Resp", resp)
	return resp
}

// POST sends an application/x-www-form-urlencoded HTTP POST request to uri and returns the response.
func (this *TestClient) POST(uri string, form url.Values, reqFilters ...func(*http.Request)) *http.Response {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "http://localhost"+uri, strings.NewReader(form.Encode()))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	this.cookieJar.WriteCookies(req)
	for _, f := range reqFilters {
		f(req)
	}
	rec := httptest.NewRecorder()
	this.app.ServeHTTP(rec, req)
	resp := rec.Result()
	this.cookieJar.ReadCookies(resp)
	GetLogger().Debug("POST "+uri, "Req", req, "Resp", resp)
	return resp
}

// CookieJar returns the client's underlying [*CookieJar].
func (this *TestClient) CookieJar() *CookieJar {
	return this.cookieJar
}

// GetCookieValue returns the current cookie value for name, or an empty string if unset.
func (this *TestClient) GetCookieValue(name string) string {
	return this.cookieJar.GetValue(name)
}

//go:embed testdata
var testdata embed.FS

// TestSecurityAppConfigCustomizer is a test fixture [Component] implementing [EchoConfig]
// and [EchoTemplateFS] to wire the embedded `testdata/views/login.html` template renderer.
type TestSecurityAppConfigCustomizer struct {
	Component
}

var (
	_ EchoConfig     = &TestSecurityAppConfigCustomizer{}
	_ EchoTemplateFS = &TestSecurityAppConfigCustomizer{}
)

// TemplateFS implements [EchoTemplateFS], returning the embedded testdata filesystem.
func (this *TestSecurityAppConfigCustomizer) TemplateFS() fs.FS {
	return testdata
}

type testTemplateRenderer struct {
	fsys fs.FS
}

func (r *testTemplateRenderer) Render(c *echo.Context, w io.Writer, name string, data any) error {
	tpl, err := template.ParseFS(r.fsys, name+".html")
	if err != nil {
		return fmt.Errorf("parse test template %q: %w", name, err)
	}
	if c != nil {
		if csrf := c.Get("Csrf"); csrf != nil {
			if m, ok := data.(map[string]any); ok {
				cloned := maps.Clone(m)
				cloned["Csrf"] = csrf
				data = cloned
			}
		}
	}
	if err := tpl.Execute(w, data); err != nil {
		return fmt.Errorf("execute test template %q: %w", name, err)
	}
	return nil
}

// EchoConfig implements [EchoConfig], configuring the HTML template renderer for security tests.
func (this *TestSecurityAppConfigCustomizer) EchoConfig(config *echo.Config) {
	GetLogger().Debug("TestSecurityAppConfigCustomizer::EchoConfig called")
	config.Renderer = &testTemplateRenderer{fsys: testdata}
}

// TestSecurityAppHandlers is a global [EchoPathFilter] test fixture that embeds [RequestLogger]
// with a skip-all skipper.
type TestSecurityAppHandlers struct {
	EchoPathFilter
	RequestLogger
}

// RequestLoggerSkipper skips request logging during tests.
func (this *TestSecurityAppHandlers) RequestLoggerSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return true }
}

// TestSecurityPathAppHandlers is a path-mapped [EchoPathFilter] test fixture embedding [RequestID].
type TestSecurityPathAppHandlers struct {
	EchoPathFilter
	RequestMapping `Path:"/status"`
	RequestID
}
