package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// CsrfSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Csrf], to indicate when to skip this middleware.
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfSkipper interface {
	CsrfSkipper() echomw.Skipper
}

// CsrfAllowSecFetchSite is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Csrf], to customize handling of Sec-Fetch-Site validation failures.
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfAllowSecFetchSite interface {
	CsrfAllowSecFetchSite() func(c *echo.Context) (bool, error)
}

// CsrfGenerator is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Csrf], to customize CSRF token generation.
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfGenerator interface {
	CsrfGenerator() func() string
}

// CsrfErrorHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Csrf], to customize error responses when CSRF validation fails.
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfErrorHandler interface {
	CsrfErrorHandler() func(c *echo.Context, err error) error
}

// CsrfConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Csrf], to review and customize the [*echomw.CSRFConfig].
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfConfig interface {
	CsrfConfig(config *echomw.CSRFConfig)
}

// CsrfSecurityConfig is an interface a [Component] may implement to customize the
// [Csrf] middleware when an HttpSecurity chain is active for a server instance.
//
// Please see the [csrf] middleware documentation.
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type CsrfSecurityConfig interface {
	CsrfSecurityConfig(server string, config *echomw.CSRFConfig)
}

type csrfConfigurationProperties struct {
	tokenLookup    string
	contextKey     string
	cookieName     string
	cookieDomain   string
	cookiePath     string
	cookieSameSite string
	trustedOrigins []string
	cookieMaxAge   int
	tokenLength    uint8
	cookieSecure   bool
	cookieHTTPOnly bool
}

type csrfConfig struct {
	csrf csrfConfigurationProperties
}

var _, _ = any(&EchoMwConfig[csrfConfig]{}).(Stereotype)

func (this *csrfConfig) Config() echomw.CSRFConfig {
	config := echomw.DefaultCSRFConfig
	config.TrustedOrigins = this.csrf.trustedOrigins
	if this.csrf.tokenLength > 0 {
		config.TokenLength = this.csrf.tokenLength
	}
	if this.csrf.tokenLookup != "" {
		config.TokenLookup = this.csrf.tokenLookup
	}
	if this.csrf.contextKey != "" {
		config.ContextKey = this.csrf.contextKey
	}
	if this.csrf.cookieName != "" {
		config.CookieName = this.csrf.cookieName
	}
	config.CookieDomain = this.csrf.cookieDomain
	config.CookiePath = this.csrf.cookiePath
	if this.csrf.cookieMaxAge != 0 {
		config.CookieMaxAge = this.csrf.cookieMaxAge
	}
	config.CookieSecure = this.csrf.cookieSecure
	config.CookieHTTPOnly = this.csrf.cookieHTTPOnly
	if this.csrf.cookieSameSite != "" {
		config.CookieSameSite = ParseSameSite(this.csrf.cookieSameSite)
	}
	return config
}

// [Csrf] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's CSRF middleware.
//
// NOTE: This middleware is marked with [PostAuthorisationFilter]. When used with
// rays-web-security, embedded instances are skipped and managed automatically by the
// security filter chain.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		Csrf
//	}
//
//	func (this *ApiController) CsrfConfig(config *middleware.CSRFConfig) {
//		config.CookieSecure = true
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [CsrfSkipper], [CsrfAllowSecFetchSite], [CsrfGenerator], [CsrfErrorHandler], and
// [CsrfConfig] (plus [CsrfSecurityConfig] when managed by rays-web-security).
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					csrf:
//						tokenLength: 32
//						tokenLookup: "header:X-CSRF-Token"
//						contextKey: "csrf"
//						cookieName: "_csrf"
//						cookieDomain: ""
//						cookiePath: ""
//						cookieMaxAge: 86400
//						cookieSecure: false
//						cookieHTTPOnly: false
//						cookieSameSite: "Lax"
//						trustedOrigins: []
//
// [csrf]: https://echo.labstack.com/docs/middleware/csrf
type Csrf struct {
	PostAuthorisationFilter
	config *EchoMwConfig[csrfConfig] `@:"Inject"`
	cfg    *echomw.CSRFConfig
}

var (
	_ EchoHandler            = &Csrf{}
	_ InnerBeamPostConstruct = &Csrf{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Csrf) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(CsrfSkipper); ok {
		this.cfg.Skipper = skipper.CsrfSkipper()
	}
	if allowFn, ok := parent.(CsrfAllowSecFetchSite); ok {
		this.cfg.AllowSecFetchSiteFunc = allowFn.CsrfAllowSecFetchSite()
	}
	if gen, ok := parent.(CsrfGenerator); ok {
		this.cfg.Generator = gen.CsrfGenerator()
	}
	if errHandler, ok := parent.(CsrfErrorHandler); ok {
		this.cfg.ErrorHandler = errHandler.CsrfErrorHandler()
	}
	if customizer, ok := parent.(CsrfConfig); ok {
		customizer.CsrfConfig(this.cfg)
	}
	if this.cfg.ContextKey == "" {
		this.cfg.ContextKey = "csrf"
	}
	return nil
}

// ContextKey returns the configured Echo context key under which the CSRF token is stored.
func (this *Csrf) ContextKey() string {
	return this.cfg.ContextKey
}

// Handler implements [EchoHandler].
func (this *Csrf) Handler() echo.MiddlewareFunc {
	return echomw.CSRFWithConfig(*this.cfg)
}
