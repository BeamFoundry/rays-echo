package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// AddTrailingSlashSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [AddTrailingSlash], to indicate when to skip this middleware.
//
// Please see the [trailingslash] middleware documentation.
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type AddTrailingSlashSkipper interface {
	AddTrailingSlashSkipper() echomw.Skipper
}

// AddTrailingSlashConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [AddTrailingSlash], to review and customize the [*echomw.AddTrailingSlashConfig].
//
// Please see the [trailingslash] middleware documentation.
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type AddTrailingSlashConfig interface {
	AddTrailingSlashConfig(config *echomw.AddTrailingSlashConfig)
}

type addTrailingSlashConfigurationProperties struct {
	redirectCode int
}

type addTrailingSlashConfig struct {
	addTrailingSlash addTrailingSlashConfigurationProperties
}

var _, _ = any(&EchoMwConfig[addTrailingSlashConfig]{}).(Stereotype)

func (this *addTrailingSlashConfig) Config() echomw.AddTrailingSlashConfig {
	return echomw.AddTrailingSlashConfig{
		RedirectCode: this.addTrailingSlash.redirectCode,
	}
}

// [AddTrailingSlash] is a pre-routing middleware implementing [EchoPreHandler] to be embedded
// inside a global [EchoPathFilter], wrapping Echo v5's AddTrailingSlash middleware.
//
// # Example
//
//	type GlobalPreFilter struct {
//		EchoPathFilter
//		AddTrailingSlash
//	}
//
//	func (this *GlobalPreFilter) AddTrailingSlashConfig(config *middleware.AddTrailingSlashConfig) {
//		config.RedirectCode = http.StatusMovedPermanently
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoPathFilter]: [AddTrailingSlashSkipper] and
// [AddTrailingSlashConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					addTrailingSlash:
//						redirectCode: 0
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type AddTrailingSlash struct {
	config *EchoMwConfig[addTrailingSlashConfig] `@:"Inject"`
	cfg    *echomw.AddTrailingSlashConfig
}

var (
	_ EchoPreHandler         = &AddTrailingSlash{}
	_ InnerBeamPostConstruct = &AddTrailingSlash{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *AddTrailingSlash) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(AddTrailingSlashSkipper); ok {
		this.cfg.Skipper = skipper.AddTrailingSlashSkipper()
	}
	if customizer, ok := parent.(AddTrailingSlashConfig); ok {
		customizer.AddTrailingSlashConfig(this.cfg)
	}
	return nil
}

// PreRouting implements [EchoPreHandler] so global filters register AddTrailingSlash via [echo.Echo.Pre].
func (this *AddTrailingSlash) PreRouting() {}

// Handler implements [EchoHandler].
func (this *AddTrailingSlash) Handler() echo.MiddlewareFunc {
	return echomw.AddTrailingSlashWithConfig(*this.cfg)
}

// RemoveTrailingSlashSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RemoveTrailingSlash], to indicate when to skip this middleware.
//
// Please see the [trailingslash] middleware documentation.
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type RemoveTrailingSlashSkipper interface {
	RemoveTrailingSlashSkipper() echomw.Skipper
}

// RemoveTrailingSlashConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RemoveTrailingSlash], to review and customize the [*echomw.RemoveTrailingSlashConfig].
//
// Please see the [trailingslash] middleware documentation.
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type RemoveTrailingSlashConfig interface {
	RemoveTrailingSlashConfig(config *echomw.RemoveTrailingSlashConfig)
}

type removeTrailingSlashConfigurationProperties struct {
	redirectCode int
}

type removeTrailingSlashConfig struct {
	removeTrailingSlash removeTrailingSlashConfigurationProperties
}

var _, _ = any(&EchoMwConfig[removeTrailingSlashConfig]{}).(Stereotype)

func (this *removeTrailingSlashConfig) Config() echomw.RemoveTrailingSlashConfig {
	return echomw.RemoveTrailingSlashConfig{
		RedirectCode: this.removeTrailingSlash.redirectCode,
	}
}

// [RemoveTrailingSlash] is a pre-routing middleware implementing [EchoPreHandler] to be embedded
// inside a global [EchoPathFilter], wrapping Echo v5's RemoveTrailingSlash middleware.
//
// # Example
//
//	type GlobalPreFilter struct {
//		EchoPathFilter
//		RemoveTrailingSlash
//	}
//
//	func (this *GlobalPreFilter) RemoveTrailingSlashConfig(config *middleware.RemoveTrailingSlashConfig) {
//		config.RedirectCode = http.StatusMovedPermanently
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoPathFilter]: [RemoveTrailingSlashSkipper] and
// [RemoveTrailingSlashConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					removeTrailingSlash:
//						redirectCode: 0
//
// [trailingslash]: https://echo.labstack.com/docs/middleware/trailing-slash
type RemoveTrailingSlash struct {
	config *EchoMwConfig[removeTrailingSlashConfig] `@:"Inject"`
	cfg    *echomw.RemoveTrailingSlashConfig
}

var (
	_ EchoPreHandler         = &RemoveTrailingSlash{}
	_ InnerBeamPostConstruct = &RemoveTrailingSlash{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *RemoveTrailingSlash) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RemoveTrailingSlashSkipper); ok {
		this.cfg.Skipper = skipper.RemoveTrailingSlashSkipper()
	}
	if customizer, ok := parent.(RemoveTrailingSlashConfig); ok {
		customizer.RemoveTrailingSlashConfig(this.cfg)
	}
	return nil
}

// PreRouting implements [EchoPreHandler] so global filters register RemoveTrailingSlash via [echo.Echo.Pre].
func (this *RemoveTrailingSlash) PreRouting() {}

// Handler implements [EchoHandler].
func (this *RemoveTrailingSlash) Handler() echo.MiddlewareFunc {
	return echomw.RemoveTrailingSlashWithConfig(*this.cfg)
}
