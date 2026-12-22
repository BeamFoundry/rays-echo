package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// BodyLimitSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BodyLimit], to indicate when to skip this middleware.
//
// Please see the [bodylimit] middleware documentation.
//
// [bodylimit]: https://echo.labstack.com/docs/middleware/body-limit
type BodyLimitSkipper interface {
	BodyLimitSkipper() echomw.Skipper
}

// BodyLimitConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BodyLimit], to review and customize the [*echomw.BodyLimitConfig].
//
// Please see the [bodylimit] middleware documentation.
//
// [bodylimit]: https://echo.labstack.com/docs/middleware/body-limit
type BodyLimitConfig interface {
	BodyLimitConfig(config *echomw.BodyLimitConfig)
}

type bodyLimitConfigurationProperties struct {
	limitBytes int64
}

type bodyLimitConfig struct {
	bodyLimit bodyLimitConfigurationProperties
}

var _, _ = any(&EchoMwConfig[bodyLimitConfig]{}).(Stereotype)

func (this *bodyLimitConfig) Config() echomw.BodyLimitConfig {
	limit := this.bodyLimit.limitBytes
	if limit <= 0 {
		limit = 2 << 20 // 2MB default
	}
	return echomw.BodyLimitConfig{
		LimitBytes: limit,
	}
}

// [BodyLimit] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's BodyLimit middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		BodyLimit
//	}
//
//	func (this *ApiController) BodyLimitConfig(config *middleware.BodyLimitConfig) {
//		config.LimitBytes = 4 << 20
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [BodyLimitSkipper] and [BodyLimitConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					bodyLimit:
//						limitBytes: 2097152 # 2MB
//
// [bodylimit]: https://echo.labstack.com/docs/middleware/body-limit
type BodyLimit struct {
	config *EchoMwConfig[bodyLimitConfig] `@:"Inject"`
	cfg    *echomw.BodyLimitConfig
}

var (
	_ EchoHandler            = &BodyLimit{}
	_ InnerBeamPostConstruct = &BodyLimit{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *BodyLimit) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(BodyLimitSkipper); ok {
		this.cfg.Skipper = skipper.BodyLimitSkipper()
	}
	if customizer, ok := parent.(BodyLimitConfig); ok {
		customizer.BodyLimitConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *BodyLimit) Handler() echo.MiddlewareFunc {
	return echomw.BodyLimitWithConfig(*this.cfg)
}
