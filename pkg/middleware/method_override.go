package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// MethodOverrideSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [MethodOverride], to indicate when to skip this middleware.
//
// Please see the [methodoverride] middleware documentation.
//
// [methodoverride]: https://echo.labstack.com/docs/middleware/method-override
type MethodOverrideSkipper interface {
	MethodOverrideSkipper() echomw.Skipper
}

// MethodOverrideGetter is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [MethodOverride], to customize how the overridden HTTP method is extracted.
//
// Please see the [methodoverride] middleware documentation.
//
// [methodoverride]: https://echo.labstack.com/docs/middleware/method-override
type MethodOverrideGetter interface {
	MethodOverrideGetter() echomw.MethodOverrideGetter
}

// MethodOverrideConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [MethodOverride], to review and customize the [*echomw.MethodOverrideConfig].
//
// Please see the [methodoverride] middleware documentation.
//
// [methodoverride]: https://echo.labstack.com/docs/middleware/method-override
type MethodOverrideConfig interface {
	MethodOverrideConfig(config *echomw.MethodOverrideConfig)
}

type methodOverrideConfigurationProperties struct {
	header string
}

type methodOverrideConfig struct {
	methodOverride methodOverrideConfigurationProperties
}

var _, _ = any(&EchoMwConfig[methodOverrideConfig]{}).(Stereotype)

func (this *methodOverrideConfig) Config() echomw.MethodOverrideConfig {
	config := echomw.DefaultMethodOverrideConfig
	if this.methodOverride.header != "" {
		config.Getter = echomw.MethodFromHeader(this.methodOverride.header)
	}
	return config
}

// [MethodOverride] is a pre-routing middleware implementing [EchoPreHandler] to be embedded
// inside a global [EchoPathFilter], wrapping Echo v5's MethodOverride middleware.
//
// # Example
//
//	type GlobalPreFilter struct {
//		EchoPathFilter
//		MethodOverride
//	}
//
//	func (this *GlobalPreFilter) MethodOverrideGetter() middleware.MethodOverrideGetter {
//		return middleware.MethodFromForm("_method")
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoPathFilter]: [MethodOverrideSkipper], [MethodOverrideGetter],
// and [MethodOverrideConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					methodOverride:
//						header: "X-HTTP-Method-Override"
//
// [methodoverride]: https://echo.labstack.com/docs/middleware/method-override
type MethodOverride struct {
	config *EchoMwConfig[methodOverrideConfig] `@:"Inject"`
	cfg    *echomw.MethodOverrideConfig
}

var (
	_ EchoPreHandler         = &MethodOverride{}
	_ InnerBeamPostConstruct = &MethodOverride{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *MethodOverride) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(MethodOverrideSkipper); ok {
		this.cfg.Skipper = skipper.MethodOverrideSkipper()
	}
	if getter, ok := parent.(MethodOverrideGetter); ok {
		this.cfg.Getter = getter.MethodOverrideGetter()
	}
	if customizer, ok := parent.(MethodOverrideConfig); ok {
		customizer.MethodOverrideConfig(this.cfg)
	}
	return nil
}

// PreRouting implements [EchoPreHandler] so global filters register MethodOverride via [echo.Echo.Pre].
func (this *MethodOverride) PreRouting() {}

// Handler implements [EchoHandler].
func (this *MethodOverride) Handler() echo.MiddlewareFunc {
	return echomw.MethodOverrideWithConfig(*this.cfg)
}
