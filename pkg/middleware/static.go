package middleware

import (
	"io/fs"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// StaticSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Static], to indicate when to skip this middleware.
//
// Please see the [static] middleware documentation.
//
// [static]: https://echo.labstack.com/docs/middleware/static
type StaticSkipper interface {
	StaticSkipper() echomw.Skipper
}

// StaticFilesystem is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Static], to supply an [fs.FS] for static assets.
//
// Please see the [static] middleware documentation.
//
// [static]: https://echo.labstack.com/docs/middleware/static
type StaticFilesystem interface {
	StaticFilesystem() fs.FS
}

// StaticConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Static], to review and customize the [*echomw.StaticConfig].
//
// Please see the [static] middleware documentation.
//
// [static]: https://echo.labstack.com/docs/middleware/static
type StaticConfig interface {
	StaticConfig(config *echomw.StaticConfig)
}

type staticConfigurationProperties struct {
	root                  string
	index                 string
	directoryListTemplate string
	html5                 bool
	browse                bool
	ignoreBase            bool
	enablePathUnescaping  bool
}

type staticConfig struct {
	static staticConfigurationProperties
}

var _, _ = any(&EchoMwConfig[staticConfig]{}).(Stereotype)

func (this *staticConfig) Config() echomw.StaticConfig {
	config := echomw.DefaultStaticConfig
	if this.static.root != "" {
		config.Root = this.static.root
	} else {
		config.Root = "."
	}
	if this.static.index != "" {
		config.Index = this.static.index
	}
	config.HTML5 = this.static.html5
	config.Browse = this.static.browse
	config.IgnoreBase = this.static.ignoreBase
	config.EnablePathUnescaping = this.static.enablePathUnescaping
	config.DirectoryListTemplate = this.static.directoryListTemplate
	return config
}

// [Static] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's Static file serving middleware.
//
// # Example
//
//	type AssetsPathFilter struct {
//		EchoPathFilter
//		Static
//	}
//
//	func (this *AssetsPathFilter) StaticFilesystem() fs.FS {
//		return assetsFS
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [StaticSkipper], [StaticFilesystem], and [StaticConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					static:
//						root: "."
//						index: "index.html"
//						html5: false
//						browse: false
//						ignoreBase: false
//						enablePathUnescaping: false
//						directoryListTemplate: ""
//
// [static]: https://echo.labstack.com/docs/middleware/static
type Static struct {
	config *EchoMwConfig[staticConfig] `@:"Inject"`
	cfg    *echomw.StaticConfig
}

var (
	_ EchoHandler             = &Static{}
	_ EchoPostSecurityHandler = &Static{}
	_ InnerBeamPostConstruct  = &Static{}
)

// PostSecurity implements [EchoPostSecurityHandler].
func (*Static) PostSecurity() {}

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Static) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(StaticSkipper); ok {
		this.cfg.Skipper = skipper.StaticSkipper()
	}
	if fsys, ok := parent.(StaticFilesystem); ok {
		this.cfg.Filesystem = fsys.StaticFilesystem()
	}
	if customizer, ok := parent.(StaticConfig); ok {
		customizer.StaticConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Static) Handler() echo.MiddlewareFunc {
	return echomw.StaticWithConfig(*this.cfg)
}
