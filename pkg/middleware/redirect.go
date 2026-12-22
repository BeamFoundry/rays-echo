package middleware

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RedirectSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Redirect], to indicate when to skip this middleware.
//
// Please see the [redirect] middleware documentation.
//
// [redirect]: https://echo.labstack.com/docs/middleware/redirect
type RedirectSkipper interface {
	RedirectSkipper() echomw.Skipper
}

// RedirectConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Redirect], to review and customize the [*echomw.RedirectConfig].
//
// Please see the [redirect] middleware documentation.
//
// [redirect]: https://echo.labstack.com/docs/middleware/redirect
type RedirectConfig interface {
	RedirectConfig(config *echomw.RedirectConfig)
}

type redirectConfigurationProperties struct {
	mode string
	code int
}

type redirectConfig struct {
	redirect redirectConfigurationProperties
}

var _, _ = any(&EchoMwConfig[redirectConfig]{}).(Stereotype)

func (this *redirectConfig) Config() (cfg echomw.RedirectConfig, mode string) {
	code := this.redirect.code
	if code == 0 {
		code = http.StatusMovedPermanently
	}
	return echomw.RedirectConfig{
		Code: code,
	}, this.redirect.mode
}

// [Redirect] is a pre-routing middleware implementing [EchoPreHandler] to be embedded inside
// a global [EchoPathFilter], wrapping Echo v5's HTTPS/WWW redirect middlewares.
//
// Supported `mode` values (case-insensitive): `"HTTPS"` (default), `"HTTPSWWW"`,
// `"HTTPSNonWWW"`, `"WWW"`, and `"NonWWW"`.
//
// # Example
//
//	type GlobalPreFilter struct {
//		EchoPathFilter
//		Redirect
//	}
//
//	func (this *GlobalPreFilter) RedirectConfig(config *middleware.RedirectConfig) {
//		config.Code = http.StatusTemporaryRedirect
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoPathFilter]: [RedirectSkipper] and [RedirectConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					redirect:
//						mode: "HTTPS"
//						code: 301
//
// [redirect]: https://echo.labstack.com/docs/middleware/redirect
type Redirect struct {
	config *EchoMwConfig[redirectConfig] `@:"Inject"`
	cfg    *echomw.RedirectConfig
	mode   string
}

var (
	_ EchoPreHandler         = &Redirect{}
	_ InnerBeamPostConstruct = &Redirect{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Redirect) PostConstruct(parent any) Error {
	cfg, mode := this.config.GetConfig(parent).Config()
	this.cfg = &cfg
	this.mode = mode
	if skipper, ok := parent.(RedirectSkipper); ok {
		this.cfg.Skipper = skipper.RedirectSkipper()
	}
	if customizer, ok := parent.(RedirectConfig); ok {
		customizer.RedirectConfig(this.cfg)
	}
	return nil
}

// PreRouting implements [EchoPreHandler] so global filters register Redirect via [echo.Echo.Pre].
func (this *Redirect) PreRouting() {}

// Handler implements [EchoHandler].
func (this *Redirect) Handler() echo.MiddlewareFunc {
	switch strings.ToLower(strings.TrimSpace(this.mode)) {
	case "httpswww":
		return echomw.HTTPSWWWRedirectWithConfig(*this.cfg)
	case "httpsnonwww":
		return echomw.HTTPSNonWWWRedirectWithConfig(*this.cfg)
	case "www":
		return echomw.WWWRedirectWithConfig(*this.cfg)
	case "nonwww":
		return echomw.NonWWWRedirectWithConfig(*this.cfg)
	default:
		return echomw.HTTPSRedirectWithConfig(*this.cfg)
	}
}
