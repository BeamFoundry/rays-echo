package middleware

import (
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// ContextTimeoutSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [ContextTimeout], to indicate when to skip this middleware.
//
// Please see the [contexttimeout] middleware documentation.
//
// [contexttimeout]: https://echo.labstack.com/docs/middleware/context-timeout
type ContextTimeoutSkipper interface {
	ContextTimeoutSkipper() echomw.Skipper
}

// ContextTimeoutErrorHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [ContextTimeout], to customize error handling when the request context times out.
//
// Please see the [contexttimeout] middleware documentation.
//
// [contexttimeout]: https://echo.labstack.com/docs/middleware/context-timeout
type ContextTimeoutErrorHandler interface {
	ContextTimeoutErrorHandler() func(c *echo.Context, err error) error
}

// ContextTimeoutConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [ContextTimeout], to review and customize the [*echomw.ContextTimeoutConfig].
//
// Please see the [contexttimeout] middleware documentation.
//
// [contexttimeout]: https://echo.labstack.com/docs/middleware/context-timeout
type ContextTimeoutConfig interface {
	ContextTimeoutConfig(config *echomw.ContextTimeoutConfig)
}

type contextTimeoutConfigurationProperties struct {
	timeout time.Duration
}

type contextTimeoutConfig struct {
	contextTimeout contextTimeoutConfigurationProperties
}

var _, _ = any(&EchoMwConfig[contextTimeoutConfig]{}).(Stereotype)

func (this *contextTimeoutConfig) Config() echomw.ContextTimeoutConfig {
	timeout := this.contextTimeout.timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return echomw.ContextTimeoutConfig{
		Timeout: timeout,
	}
}

// [ContextTimeout] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's ContextTimeout middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		ContextTimeout
//	}
//
//	func (this *ApiController) ContextTimeoutConfig(config *middleware.ContextTimeoutConfig) {
//		config.Timeout = 5 * time.Second
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [ContextTimeoutSkipper], [ContextTimeoutErrorHandler], and [ContextTimeoutConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					contextTimeout:
//						timeout: 30s
//
// [contexttimeout]: https://echo.labstack.com/docs/middleware/context-timeout
type ContextTimeout struct {
	config *EchoMwConfig[contextTimeoutConfig] `@:"Inject"`
	cfg    *echomw.ContextTimeoutConfig
}

var (
	_ EchoHandler            = &ContextTimeout{}
	_ InnerBeamPostConstruct = &ContextTimeout{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *ContextTimeout) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(ContextTimeoutSkipper); ok {
		this.cfg.Skipper = skipper.ContextTimeoutSkipper()
	}
	if errHandler, ok := parent.(ContextTimeoutErrorHandler); ok {
		this.cfg.ErrorHandler = errHandler.ContextTimeoutErrorHandler()
	}
	if customizer, ok := parent.(ContextTimeoutConfig); ok {
		customizer.ContextTimeoutConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *ContextTimeout) Handler() echo.MiddlewareFunc {
	return echomw.ContextTimeoutWithConfig(*this.cfg)
}
