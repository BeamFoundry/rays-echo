package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// CorsSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [CORS], to indicate when to skip this middleware.
//
// Please see the [cors] middleware documentation.
//
// [cors]: https://echo.labstack.com/docs/middleware/cors
type CorsSkipper interface {
	CorsSkipper() echomw.Skipper
}

// CorsAllowOriginFunc is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [CORS], to supply a custom dynamic origin validation callback
// ([echomw.CORSConfig.UnsafeAllowOriginFunc]).
//
// Please see the [cors] middleware documentation.
//
// [cors]: https://echo.labstack.com/docs/middleware/cors
type CorsAllowOriginFunc interface {
	CorsAllowOriginFunc() func(c *echo.Context, origin string) (allowedOrigin string, allowed bool, err error)
}

// CorsConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [CORS], to review and customize the [*echomw.CORSConfig].
//
// Please see the [cors] middleware documentation.
//
// [cors]: https://echo.labstack.com/docs/middleware/cors
type CorsConfig interface {
	CorsConfig(config *echomw.CORSConfig)
}

type corsConfigurationProperties struct {
	allowOrigins     []string
	allowMethods     []string
	allowHeaders     []string
	exposeHeaders    []string
	maxAge           int
	allowCredentials bool
}

type corsConfig struct {
	cors corsConfigurationProperties
}

var _, _ = any(&EchoMwConfig[corsConfig]{}).(Stereotype)

func (this *corsConfig) Config() echomw.CORSConfig {
	return echomw.CORSConfig{
		AllowOrigins:     this.cors.allowOrigins,
		AllowMethods:     this.cors.allowMethods,
		AllowHeaders:     this.cors.allowHeaders,
		AllowCredentials: this.cors.allowCredentials,
		ExposeHeaders:    this.cors.exposeHeaders,
		MaxAge:           this.cors.maxAge,
	}
}

// [CORS] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's CORS middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		CORS
//	}
//
//	func (this *ApiController) CorsConfig(config *middleware.CORSConfig) {
//		config.AllowOrigins = []string{"https://example.com"}
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [CorsSkipper], [CorsAllowOriginFunc], and [CorsConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					cors:
//						allowOrigins: ["*"]
//						allowMethods: []
//						allowHeaders: []
//						allowCredentials: false
//						exposeHeaders: []
//						maxAge: 0
//
// [cors]: https://echo.labstack.com/docs/middleware/cors
type CORS struct {
	config *EchoMwConfig[corsConfig] `@:"Inject"`
	cfg    *echomw.CORSConfig
}

var (
	_ EchoHandler            = &CORS{}
	_ InnerBeamPostConstruct = &CORS{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *CORS) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(CorsSkipper); ok {
		this.cfg.Skipper = skipper.CorsSkipper()
	}
	if allowFn, ok := parent.(CorsAllowOriginFunc); ok {
		this.cfg.UnsafeAllowOriginFunc = allowFn.CorsAllowOriginFunc()
	}
	if customizer, ok := parent.(CorsConfig); ok {
		customizer.CorsConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *CORS) Handler() echo.MiddlewareFunc {
	return echomw.CORSWithConfig(*this.cfg)
}
