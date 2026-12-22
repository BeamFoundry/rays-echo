package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// BodyDumpSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BodyDump], to indicate when to skip this middleware.
//
// Please see the [bodydump] middleware documentation.
//
// [bodydump]: https://echo.labstack.com/docs/middleware/body-dump
type BodyDumpSkipper interface {
	BodyDumpSkipper() echomw.Skipper
}

// BodyDumpHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BodyDump], to supply the callback receiving dumped request/response payloads.
//
// Please see the [bodydump] middleware documentation.
//
// [bodydump]: https://echo.labstack.com/docs/middleware/body-dump
type BodyDumpHandler interface {
	BodyDumpHandler() echomw.BodyDumpHandler
}

// BodyDumpConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BodyDump], to review and customize the [*echomw.BodyDumpConfig].
//
// Please see the [bodydump] middleware documentation.
//
// [bodydump]: https://echo.labstack.com/docs/middleware/body-dump
type BodyDumpConfig interface {
	BodyDumpConfig(config *echomw.BodyDumpConfig)
}

type bodyDumpConfigurationProperties struct {
	maxRequestBytes  int64
	maxResponseBytes int64
}

type bodyDumpConfig struct {
	bodyDump bodyDumpConfigurationProperties
}

var _, _ = any(&EchoMwConfig[bodyDumpConfig]{}).(Stereotype)

func (this *bodyDumpConfig) Config() echomw.BodyDumpConfig {
	return echomw.BodyDumpConfig{
		MaxRequestBytes:  this.bodyDump.maxRequestBytes,
		MaxResponseBytes: this.bodyDump.maxResponseBytes,
	}
}

// [BodyDump] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's BodyDump middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		BodyDump
//	}
//
//	func (this *ApiController) BodyDumpHandler() middleware.BodyDumpHandler {
//		return func(c *echo.Context, reqBody, resBody []byte, err error) {
//			// inspect request and response payloads
//		}
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [BodyDumpSkipper], [BodyDumpHandler], and [BodyDumpConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					bodyDump:
//						maxRequestBytes: 5242880 # 5MB
//						maxResponseBytes: 5242880 # 5MB
//
// [bodydump]: https://echo.labstack.com/docs/middleware/body-dump
type BodyDump struct {
	config *EchoMwConfig[bodyDumpConfig] `@:"Inject"`
	cfg    *echomw.BodyDumpConfig
}

var (
	_ EchoHandler            = &BodyDump{}
	_ InnerBeamPostConstruct = &BodyDump{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *BodyDump) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(BodyDumpSkipper); ok {
		this.cfg.Skipper = skipper.BodyDumpSkipper()
	}
	if handler, ok := parent.(BodyDumpHandler); ok {
		this.cfg.Handler = handler.BodyDumpHandler()
	}
	if customizer, ok := parent.(BodyDumpConfig); ok {
		customizer.BodyDumpConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *BodyDump) Handler() echo.MiddlewareFunc {
	return echomw.BodyDumpWithConfig(*this.cfg)
}
