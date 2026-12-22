package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// DecompressSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Decompress], to indicate when to skip this middleware.
//
// Please see the [decompress] middleware documentation.
//
// [decompress]: https://echo.labstack.com/docs/middleware/decompress
type DecompressSkipper interface {
	DecompressSkipper() echomw.Skipper
}

// DecompressDecompressor is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Decompress], to supply a custom [echomw.Decompressor] pool.
//
// Please see the [decompress] middleware documentation.
//
// [decompress]: https://echo.labstack.com/docs/middleware/decompress
type DecompressDecompressor interface {
	DecompressDecompressor() echomw.Decompressor
}

// DecompressConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Decompress], to review and customize the [*echomw.DecompressConfig].
//
// Please see the [decompress] middleware documentation.
//
// [decompress]: https://echo.labstack.com/docs/middleware/decompress
type DecompressConfig interface {
	DecompressConfig(config *echomw.DecompressConfig)
}

type decompressConfigurationProperties struct {
	maxDecompressedSize int64
}

type decompressConfig struct {
	decompress decompressConfigurationProperties
}

var _, _ = any(&EchoMwConfig[decompressConfig]{}).(Stereotype)

func (this *decompressConfig) Config() echomw.DecompressConfig {
	return echomw.DecompressConfig{
		MaxDecompressedSize: this.decompress.maxDecompressedSize,
	}
}

// [Decompress] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's Decompress request decompression middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		Decompress
//	}
//
//	func (this *ApiController) DecompressConfig(config *middleware.DecompressConfig) {
//		config.MaxDecompressedSize = 10 << 20
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [DecompressSkipper], [DecompressDecompressor], and [DecompressConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					decompress:
//						maxDecompressedSize: 104857600 # 100MB
//
// [decompress]: https://echo.labstack.com/docs/middleware/decompress
type Decompress struct {
	config *EchoMwConfig[decompressConfig] `@:"Inject"`
	cfg    *echomw.DecompressConfig
}

var (
	_ EchoHandler            = &Decompress{}
	_ InnerBeamPostConstruct = &Decompress{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Decompress) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(DecompressSkipper); ok {
		this.cfg.Skipper = skipper.DecompressSkipper()
	}
	if decompressor, ok := parent.(DecompressDecompressor); ok {
		this.cfg.GzipDecompressPool = decompressor.DecompressDecompressor()
	}
	if customizer, ok := parent.(DecompressConfig); ok {
		customizer.DecompressConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Decompress) Handler() echo.MiddlewareFunc {
	return echomw.DecompressWithConfig(*this.cfg)
}
