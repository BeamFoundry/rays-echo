package security

import (
	"context"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// EchoSecurityAppHandler is a prototype component forged per secured Echo server to bridge
// rays-web-security's [SecurityFilterChain] with Echo's [Session] and [Csrf] middlewares.
//
//nolint:govet // Embedded stereotype & middleware layout matches Rays prototype conventions.
type EchoSecurityAppHandler struct {
	Component
	Prototype

	securityContextHolder Optional[SecurityContextHolder] `@:"Inject"`
	csrfSecurityConfig    Optional[CsrfSecurityConfig]    `@:"Inject"`
	sessionSecurityConfig Optional[SessionSecurityConfig] `@:"Inject"`
	logger                Logging                         `@:"Inject"`

	csrfSkipper       func(SecurityHandler) bool
	sessionSkipper    func(SecurityHandler) bool
	sessionCookieName string
	secCtxHolder      SecurityContextHolder

	instance string
	app      *echo.Echo
	*EchoSecurityRouter

	Session
	Csrf
}

var (
	_    SecurityAppHandler = &EchoSecurityAppHandler{}
	_    SessionConfig      = &EchoSecurityAppHandler{}
	_    SessionSkipper     = &EchoSecurityAppHandler{}
	_    CsrfConfig         = &EchoSecurityAppHandler{}
	_    CsrfSkipper        = &EchoSecurityAppHandler{}
	_    CsrfErrorHandler   = &EchoSecurityAppHandler{}
	_, _                    = any(&EchoSecurityAppHandler{}).(Stereotype)
)

// WithContext implements [PrototypeWithContext], binding the forged handler to the target [*echo.Echo].
func (this *EchoSecurityAppHandler) WithContext(ctx context.Context) Error {
	if proxy := ctx.Value(PrototypeContextProxyType); proxy != nil {
		app, ok := proxy.(*echo.Echo)
		holder, hasHolder := this.securityContextHolder.Get()
		if !ok || !hasHolder {
			return NewError("SecurityStateError", "Unable to use securityContextHolder, HttpSecurity will not be enabled")
		}
		this.app = app
		this.secCtxHolder = holder
		this.EchoSecurityRouter = EchoSecurityRouter{}.New(this.app)
		if instance, ok := ctx.Value(PrototypeContextProxyInstance).(string); ok {
			this.logger.Debug("EchoSecurityAppHandler", "instance", instance)
			this.instance = instance
		}
	}
	return nil
}

// ServerName implements [internal.ServerNameProvider], allowing embedded [Session] and [Csrf]
// middlewares to resolve per-server YAML configuration under `rays.echo.servers.<instance>`.
func (this *EchoSecurityAppHandler) ServerName() string {
	return this.instance
}

// EnableCsrf implements [SecurityAppHandler].
func (this *EchoSecurityAppHandler) EnableCsrf(skipper func(SecurityHandler) bool) {
	this.csrfSkipper = skipper
	this.app.Use(this.Csrf.Handler())
	csrfKey := this.ContextKey()
	this.app.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if token, ok := c.Get(csrfKey).(string); ok && token != "" {
				c.Set("Csrf", token)
			}
			return next(c)
		}
	})
}

// EnableSession implements [SecurityAppHandler].
func (this *EchoSecurityAppHandler) EnableSession(skipper func(SecurityHandler) bool) {
	this.sessionSkipper = skipper
	this.app.Use(this.Session.Handler())
}

// CsrfConfig implements [CsrfConfig].
func (this *EchoSecurityAppHandler) CsrfConfig(config *echomw.CSRFConfig) {
	config.TokenLookup = "form:_csrf,header:X-Csrf-Token"
	if cfg, ok := this.csrfSecurityConfig.Get(); ok {
		cfg.CsrfSecurityConfig(this.instance, config)
	}
}

// SessionConfig implements [SessionConfig].
func (this *EchoSecurityAppHandler) SessionConfig(config *SessionMiddlewareConfig) {
	if cfg, ok := this.sessionSecurityConfig.Get(); ok {
		cfg.SessionSecurityConfig(this.instance, config)
	}
	this.sessionCookieName = config.CookieName
}

// HasSession implements [SecurityAppHandler].
func (this *EchoSecurityAppHandler) HasSession(handler SecurityHandler) bool {
	h := handler.(*EchoSecurityHandler)
	c, err := h.ctx.Cookie(this.sessionCookieName)
	return err == nil && c.Value != ""
}

// PostAuthorizationFilter implements [SecurityAppHandler].
func (this *EchoSecurityAppHandler) PostAuthorizationFilter(handler SecurityHandler) {
	if h, ok := handler.(*EchoSecurityHandler); ok && this.secCtxHolder != nil {
		h.ctx.Set("httpPolicy", this.secCtxHolder.GetContext().GetHTTPPolicyDebugValue())
	}
}

// SessionSkipper implements [SessionSkipper].
func (this *EchoSecurityAppHandler) SessionSkipper() echomw.Skipper {
	return func(c *echo.Context) bool {
		return this.sessionSkipper(EchoSecurityHandler{}.New(c, nil))
	}
}

// CsrfSkipper implements [CsrfSkipper].
func (this *EchoSecurityAppHandler) CsrfSkipper() echomw.Skipper {
	return func(c *echo.Context) bool {
		return this.csrfSkipper(EchoSecurityHandler{}.New(c, nil))
	}
}

// CsrfErrorHandler implements [CsrfErrorHandler].
func (this *EchoSecurityAppHandler) CsrfErrorHandler() func(*echo.Context, error) error {
	return func(_ *echo.Context, err error) error {
		this.logger.Error("CsrfErrorHandler()", "error", err)
		return echo.ErrForbidden
	}
}
