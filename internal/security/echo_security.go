// Package security implements the rays-web-security connector for Echo v5.
package security

import (
	"crypto/tls"
	"maps"
	"net/http"
	"net/url"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
)

type echoRouter interface {
	Group(prefix string, m ...echo.MiddlewareFunc) *echo.Group
	Use(middleware ...echo.MiddlewareFunc)
	GET(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) echo.RouteInfo
	POST(path string, h echo.HandlerFunc, m ...echo.MiddlewareFunc) echo.RouteInfo
}

// EchoSecurityRouter adapts an [*echo.Echo] or [*echo.Group] to rays-web-security's [SecurityRouter].
type EchoSecurityRouter struct {
	router echoRouter
}

var _ SecurityRouter = &EchoSecurityRouter{}

// New creates a new [*EchoSecurityRouter] backed by app.
func (this EchoSecurityRouter) New(app *echo.Echo) *EchoSecurityRouter {
	this.router = app
	return &this
}

// Group implements [SecurityRouter].
func (this *EchoSecurityRouter) Group(path string) SecurityRouter {
	return &EchoSecurityRouter{router: this.router.Group(path)}
}

// Use implements [SecurityRouter].
func (this *EchoSecurityRouter) Use(handler func(SecurityHandler) error) {
	this.router.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			return handler(EchoSecurityHandler{}.New(c, next))
		}
	})
}

// Get implements [SecurityRouter].
func (this *EchoSecurityRouter) Get(path string, handler func(SecurityHandler) error) {
	this.router.GET(path, func(c *echo.Context) error {
		return handler(EchoSecurityHandler{}.New(c, nil))
	})
}

// Post implements [SecurityRouter].
func (this *EchoSecurityRouter) Post(path string, handler func(SecurityHandler) error) {
	this.router.POST(path, func(c *echo.Context) error {
		return handler(EchoSecurityHandler{}.New(c, nil))
	})
}

// EchoSecurityHandler implements rays-web-security's [SecurityHandler] and
// [TLSConnectionHandler] over an Echo v5 [*echo.Context].
type EchoSecurityHandler struct {
	ctx  *echo.Context
	next echo.HandlerFunc
}

var (
	_ SecurityHandler      = &EchoSecurityHandler{}
	_ TLSConnectionHandler = &EchoSecurityHandler{}
)

// New creates a new [*EchoSecurityHandler] wrapping c and an optional next middleware handler.
func (this EchoSecurityHandler) New(c *echo.Context, next echo.HandlerFunc) *EchoSecurityHandler {
	this.ctx = c
	this.next = next
	return &this
}

// TLSConnectionState implements [TLSConnectionHandler].
func (this *EchoSecurityHandler) TLSConnectionState() *tls.ConnectionState {
	if this.ctx != nil && this.ctx.Request() != nil {
		return this.ctx.Request().TLS
	}
	return nil
}

// Cookie implements [SecurityHandler].
func (this *EchoSecurityHandler) Cookie(name string) (*http.Cookie, error) {
	return this.ctx.Cookie(name)
}

// SetCookie implements [SecurityHandler].
func (this *EchoSecurityHandler) SetCookie(cookie *http.Cookie) {
	this.ctx.SetCookie(cookie)
}

// FormValue implements [SecurityHandler].
func (this *EchoSecurityHandler) FormValue(name string) string {
	return this.ctx.FormValue(name)
}

// Header implements [SecurityHandler].
func (this *EchoSecurityHandler) Header(name string) string {
	return this.ctx.Request().Header.Get(name)
}

// SetHeader implements [SecurityHandler].
func (this *EchoSecurityHandler) SetHeader(name, value string) {
	this.ctx.Response().Header().Set(name, value)
}

func (this *EchoSecurityHandler) sessionForWrite() (*sessions.Session, bool) {
	if SessionStoreFromContext(this.ctx) == nil {
		return nil, false
	}
	sess, err := SessionFromContext(this.ctx)
	if err != nil && (sess == nil || !IsRecoverableSessionReadError(err)) {
		// Unrecoverable store read error (e.g. filesystem permission/I/O failure): mark dirty so
		// pre-commit persistence surfaces the failure instead of overwriting stored state.
		MarkSessionDirty(this.ctx)
		return nil, false
	}
	return sess, true
}

// SessionValue implements [SecurityHandler].
func (this *EchoSecurityHandler) SessionValue(key string) any {
	sess, err := SessionFromContext(this.ctx)
	if err != nil && (sess == nil || !IsRecoverableSessionReadError(err)) {
		return nil
	}
	return sess.Values[key]
}

// SetSessionValue implements [SecurityHandler].
func (this *EchoSecurityHandler) SetSessionValue(key string, obj any) {
	sess, ok := this.sessionForWrite()
	if !ok {
		return
	}
	sess.Values[key] = obj
	MarkSessionDirty(this.ctx)
}

// SessionRefresh implements [SecurityHandler], regenerating the session ID while preserving
// existing session values to prevent session fixation attacks. Predecessor retirement is
// deferred until the replacement session is persisted so serialization failures cannot drop
// the existing session.
func (this *EchoSecurityHandler) SessionRefresh() {
	sess, ok := this.sessionForWrite()
	if !ok {
		return
	}
	oldID := sess.ID
	sess.ID = ""
	sess.IsNew = true
	MarkSessionRotate(this.ctx, oldID)
}

// SessionReset implements [SecurityHandler], clearing all session values and expiring the cookie.
func (this *EchoSecurityHandler) SessionReset() {
	sess, ok := this.sessionForWrite()
	if !ok {
		return
	}
	clear(sess.Values)
	sess.Options.MaxAge = -1
	MarkSessionDirty(this.ctx)
}

// URL implements [SecurityHandler].
func (this *EchoSecurityHandler) URL() *url.URL {
	req := this.ctx.Request()
	u := *req.URL
	if u.Scheme == "" {
		u.Scheme = this.ctx.Scheme()
	}
	if u.Host == "" {
		u.Host = req.Host
	}
	return &u
}

// Method implements [SecurityHandler].
func (this *EchoSecurityHandler) Method() string {
	return this.ctx.Request().Method
}

// Path implements [SecurityHandler], returning the actual request URL path rather than
// Echo's matched route pattern.
func (this *EchoSecurityHandler) Path() string {
	return this.ctx.Request().URL.Path
}

// BindBody implements [SecurityHandler], binding request data into obj and running the
// registered [echo.Validator] when present.
func (this *EchoSecurityHandler) BindBody(obj any) error {
	if err := this.ctx.Bind(obj); err != nil {
		return err
	}
	if this.ctx.Echo().Validator != nil {
		return this.ctx.Validate(obj)
	}
	return nil
}

// Error implements [SecurityHandler].
func (this *EchoSecurityHandler) Error(code int, message string) error {
	return echo.NewHTTPError(code, message)
}

// Next implements [SecurityHandler].
func (this *EchoSecurityHandler) Next() error {
	if this.next != nil {
		return this.next(this.ctx)
	}
	return nil
}

// Redirect implements [SecurityHandler], flushing any dirty session before committing the redirect
// so persistence failures abort the redirect rather than acknowledging login success.
func (this *EchoSecurityHandler) Redirect(to string, code int) error {
	if err := SaveSessionIfDirty(this.ctx); err != nil {
		return err
	}
	return this.ctx.Redirect(code, to)
}

// RenderView implements [SecurityHandler], flushing any dirty session and propagating the CSRF
// token from context when present.
func (this *EchoSecurityHandler) RenderView(view string, data map[string]any) error {
	if err := SaveSessionIfDirty(this.ctx); err != nil {
		return err
	}
	renderData := data
	if token, ok := this.ctx.Get("Csrf").(string); ok && token != "" {
		if renderData == nil {
			renderData = map[string]any{"Csrf": token}
		} else if _, exists := renderData["Csrf"]; !exists {
			renderData = maps.Clone(renderData)
			renderData["Csrf"] = token
		}
	}
	return this.ctx.Render(http.StatusOK, view, renderData)
}

// Write implements [SecurityHandler], flushing any dirty session before writing response bytes.
func (this *EchoSecurityHandler) Write(p []byte) (n int, err error) {
	if err := SaveSessionIfDirty(this.ctx); err != nil {
		return 0, err
	}
	//nolint:wrapcheck // Direct io.Writer delegation to Echo response writer.
	return this.ctx.Response().Write(p)
}
