package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RequestIDSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestID], to indicate when to skip this middleware.
//
// Please see the [requestid] middleware documentation.
//
// [requestid]: https://echo.labstack.com/docs/middleware/request-id
type RequestIDSkipper interface {
	RequestIDSkipper() echomw.Skipper
}

// RequestIDGenerator is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestID], to supply a custom request ID generator function.
//
// Please see the [requestid] middleware documentation.
//
// [requestid]: https://echo.labstack.com/docs/middleware/request-id
type RequestIDGenerator interface {
	RequestIDGenerator() func() string
}

// RequestIDHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestID], to register a callback invoked with the resolved request ID.
//
// Please see the [requestid] middleware documentation.
//
// [requestid]: https://echo.labstack.com/docs/middleware/request-id
type RequestIDHandler interface {
	RequestIDHandler() func(c *echo.Context, requestID string)
}

// RequestIDConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestID], to review and customize the [*echomw.RequestIDConfig].
//
// Please see the [requestid] middleware documentation.
//
// [requestid]: https://echo.labstack.com/docs/middleware/request-id
type RequestIDConfig interface {
	RequestIDConfig(config *echomw.RequestIDConfig)
}

type requestIDConfigurationProperties struct {
	targetHeader string
}

type requestIDConfig struct {
	requestID requestIDConfigurationProperties
}

var _, _ = any(&EchoMwConfig[requestIDConfig]{}).(Stereotype)

func (this *requestIDConfig) Config() echomw.RequestIDConfig {
	return echomw.RequestIDConfig{
		TargetHeader: this.requestID.targetHeader,
	}
}

// [RequestID] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's RequestID middleware.
//
// # Example
//
//	type ApiPathFilter struct {
//		EchoPathFilter
//		RequestID
//	}
//
//	func (this *ApiPathFilter) RequestIDConfig(config *middleware.RequestIDConfig) {
//		config.TargetHeader = "X-Correlation-Id"
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [RequestIDSkipper], [RequestIDGenerator], [RequestIDHandler], and [RequestIDConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					requestID:
//						targetHeader: "X-Request-Id"
//
// [requestid]: https://echo.labstack.com/docs/middleware/request-id
type RequestID struct {
	config *EchoMwConfig[requestIDConfig] `@:"Inject"`
	cfg    *echomw.RequestIDConfig
}

var (
	_ EchoHandler            = &RequestID{}
	_ InnerBeamPostConstruct = &RequestID{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *RequestID) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RequestIDSkipper); ok {
		this.cfg.Skipper = skipper.RequestIDSkipper()
	}
	if gen, ok := parent.(RequestIDGenerator); ok {
		this.cfg.Generator = gen.RequestIDGenerator()
	}
	if handler, ok := parent.(RequestIDHandler); ok {
		this.cfg.RequestIDHandler = handler.RequestIDHandler()
	}
	if customizer, ok := parent.(RequestIDConfig); ok {
		customizer.RequestIDConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *RequestID) Handler() echo.MiddlewareFunc {
	return echomw.RequestIDWithConfig(*this.cfg)
}
