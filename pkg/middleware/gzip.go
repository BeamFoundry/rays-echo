package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// GzipSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Gzip], to indicate when to skip this middleware.
//
// Please see the [gzip] middleware documentation.
//
// [gzip]: https://echo.labstack.com/docs/middleware/gzip
type GzipSkipper interface {
	GzipSkipper() echomw.Skipper
}

// GzipConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Gzip], to review and customize the [*echomw.GzipConfig].
//
// Please see the [gzip] middleware documentation.
//
// [gzip]: https://echo.labstack.com/docs/middleware/gzip
type GzipConfig interface {
	GzipConfig(config *echomw.GzipConfig)
}

type gzipConfigurationProperties struct {
	level     int
	minLength int
}

type gzipConfig struct {
	gzip gzipConfigurationProperties
}

var _, _ = any(&EchoMwConfig[gzipConfig]{}).(Stereotype)

func (this *gzipConfig) Config() echomw.GzipConfig {
	return echomw.GzipConfig{
		Level:     this.gzip.level,
		MinLength: this.gzip.minLength,
	}
}

// [Gzip] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's Gzip response compression middleware.
//
// # Example
//
//	type ApiPathFilter struct {
//		EchoPathFilter
//		Gzip
//	}
//
//	func (this *ApiPathFilter) GzipConfig(config *middleware.GzipConfig) {
//		config.Level = 5
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [GzipSkipper] and [GzipConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					gzip:
//						level: -1
//						minLength: 0
//
// [gzip]: https://echo.labstack.com/docs/middleware/gzip
type Gzip struct {
	config *EchoMwConfig[gzipConfig] `@:"Inject"`
	cfg    *echomw.GzipConfig
}

var (
	_ EchoHandler            = &Gzip{}
	_ InnerBeamPostConstruct = &Gzip{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Gzip) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(GzipSkipper); ok {
		this.cfg.Skipper = skipper.GzipSkipper()
	}
	if customizer, ok := parent.(GzipConfig); ok {
		customizer.GzipConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Gzip) Handler() echo.MiddlewareFunc {
	return echomw.GzipWithConfig(*this.cfg)
}
