package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RecoverSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Recover], to indicate when to skip this middleware.
//
// Please see the [recover] middleware documentation.
//
// [recover]: https://echo.labstack.com/docs/middleware/recover
type RecoverSkipper interface {
	RecoverSkipper() echomw.Skipper
}

// RecoverConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Recover], to review and customize the [*echomw.RecoverConfig].
//
// Please see the [recover] middleware documentation.
//
// [recover]: https://echo.labstack.com/docs/middleware/recover
type RecoverConfig interface {
	RecoverConfig(config *echomw.RecoverConfig)
}

type recoverConfigurationProperties struct {
	stackSize         int
	disableStackAll   bool
	disablePrintStack bool
}

type recoverConfig struct {
	recover recoverConfigurationProperties
}

var _, _ = any(&EchoMwConfig[recoverConfig]{}).(Stereotype)

func (this *recoverConfig) Config() echomw.RecoverConfig {
	config := echomw.DefaultRecoverConfig
	if this.recover.stackSize > 0 {
		config.StackSize = this.recover.stackSize
	}
	config.DisableStackAll = this.recover.disableStackAll
	config.DisablePrintStack = this.recover.disablePrintStack
	return config
}

// [Recover] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's Recover middleware.
//
// # Example
//
//	type ApiPathFilter struct {
//		EchoPathFilter
//		Recover
//	}
//
//	func (this *ApiPathFilter) RecoverConfig(config *middleware.RecoverConfig) {
//		config.DisablePrintStack = true
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [RecoverSkipper] and [RecoverConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					recover:
//						stackSize: 4096
//						disableStackAll: false
//						disablePrintStack: false
//
// [recover]: https://echo.labstack.com/docs/middleware/recover
type Recover struct {
	config *EchoMwConfig[recoverConfig] `@:"Inject"`
	cfg    *echomw.RecoverConfig
}

var (
	_ EchoHandler            = &Recover{}
	_ InnerBeamPostConstruct = &Recover{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Recover) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RecoverSkipper); ok {
		this.cfg.Skipper = skipper.RecoverSkipper()
	}
	if customizer, ok := parent.(RecoverConfig); ok {
		customizer.RecoverConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Recover) Handler() echo.MiddlewareFunc {
	return echomw.RecoverWithConfig(*this.cfg)
}
