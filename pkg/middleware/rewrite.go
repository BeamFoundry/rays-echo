package middleware

import (
	"maps"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RewriteSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Rewrite], to indicate when to skip this middleware.
//
// Please see the [rewrite] middleware documentation.
//
// [rewrite]: https://echo.labstack.com/docs/middleware/rewrite
type RewriteSkipper interface {
	RewriteSkipper() echomw.Skipper
}

// RewriteConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Rewrite], to review and customize the [*echomw.RewriteConfig].
//
// Please see the [rewrite] middleware documentation.
//
// [rewrite]: https://echo.labstack.com/docs/middleware/rewrite
type RewriteConfig interface {
	RewriteConfig(config *echomw.RewriteConfig)
}

type rewriteConfigurationProperties struct {
	rules map[string]string
}

type rewriteConfig struct {
	rewrite rewriteConfigurationProperties
}

var _, _ = any(&EchoMwConfig[rewriteConfig]{}).(Stereotype)

func (this *rewriteConfig) Config() echomw.RewriteConfig {
	rules := make(map[string]string, len(this.rewrite.rules))
	maps.Copy(rules, this.rewrite.rules)
	return echomw.RewriteConfig{
		Rules: rules,
	}
}

// [Rewrite] is a pre-routing middleware implementing [EchoPreHandler] to be embedded inside
// a global [EchoPathFilter], wrapping Echo v5's Rewrite middleware.
//
// # Example
//
//	type GlobalPreFilter struct {
//		EchoPathFilter
//		Rewrite
//	}
//
//	func (this *GlobalPreFilter) RewriteConfig(config *middleware.RewriteConfig) {
//		config.Rules = map[string]string{"/old": "/new"}
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoPathFilter]: [RewriteSkipper] and [RewriteConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					rewrite:
//						rules: {}
//
// [rewrite]: https://echo.labstack.com/docs/middleware/rewrite
type Rewrite struct {
	config *EchoMwConfig[rewriteConfig] `@:"Inject"`
	cfg    *echomw.RewriteConfig
}

var (
	_ EchoPreHandler         = &Rewrite{}
	_ InnerBeamPostConstruct = &Rewrite{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Rewrite) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RewriteSkipper); ok {
		this.cfg.Skipper = skipper.RewriteSkipper()
	}
	if customizer, ok := parent.(RewriteConfig); ok {
		customizer.RewriteConfig(this.cfg)
	}
	return nil
}

// PreRouting implements [EchoPreHandler] so global filters register Rewrite via [echo.Echo.Pre].
func (this *Rewrite) PreRouting() {}

// Handler implements [EchoHandler].
func (this *Rewrite) Handler() echo.MiddlewareFunc {
	return echomw.RewriteWithConfig(*this.cfg)
}
