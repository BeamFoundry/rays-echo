package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// SecureSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Secure], to indicate when to skip this middleware.
//
// Please see the [secure] middleware documentation.
//
// [secure]: https://echo.labstack.com/docs/middleware/secure
type SecureSkipper interface {
	SecureSkipper() echomw.Skipper
}

// SecureConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Secure], to review and customize the [*echomw.SecureConfig].
//
// Please see the [secure] middleware documentation.
//
// [secure]: https://echo.labstack.com/docs/middleware/secure
type SecureConfig interface {
	SecureConfig(config *echomw.SecureConfig)
}

type secureConfigurationProperties struct {
	xssProtection         string
	contentTypeNosniff    string
	xFrameOptions         string
	contentSecurityPolicy string
	referrerPolicy        string
	hstsMaxAge            int
	hstsExcludeSubdomains bool
	cspReportOnly         bool
	hstsPreloadEnabled    bool
}

type secureConfig struct {
	secure secureConfigurationProperties
}

var _, _ = any(&EchoMwConfig[secureConfig]{}).(Stereotype)

func (this *secureConfig) Config() echomw.SecureConfig {
	config := echomw.DefaultSecureConfig
	config.XSSProtection = this.secure.xssProtection
	config.ContentTypeNosniff = this.secure.contentTypeNosniff
	config.XFrameOptions = this.secure.xFrameOptions
	config.HSTSMaxAge = this.secure.hstsMaxAge
	config.HSTSExcludeSubdomains = this.secure.hstsExcludeSubdomains
	config.ContentSecurityPolicy = this.secure.contentSecurityPolicy
	config.CSPReportOnly = this.secure.cspReportOnly
	config.HSTSPreloadEnabled = this.secure.hstsPreloadEnabled
	config.ReferrerPolicy = this.secure.referrerPolicy
	return config
}

// [Secure] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's Secure middleware.
//
// # Example
//
//	type ApiPathFilter struct {
//		EchoPathFilter
//		Secure
//	}
//
//	func (this *ApiPathFilter) SecureConfig(config *middleware.SecureConfig) {
//		config.XFrameOptions = "DENY"
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [SecureSkipper] and [SecureConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					secure:
//						xssProtection: "1; mode=block"
//						contentTypeNosniff: "nosniff"
//						xFrameOptions: "SAMEORIGIN"
//						hstsMaxAge: 0
//						hstsExcludeSubdomains: false
//						contentSecurityPolicy: ""
//						cspReportOnly: false
//						hstsPreloadEnabled: false
//						referrerPolicy: ""
//
// [secure]: https://echo.labstack.com/docs/middleware/secure
type Secure struct {
	config *EchoMwConfig[secureConfig] `@:"Inject"`
	cfg    *echomw.SecureConfig
}

var (
	_ EchoHandler            = &Secure{}
	_ InnerBeamPostConstruct = &Secure{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Secure) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(SecureSkipper); ok {
		this.cfg.Skipper = skipper.SecureSkipper()
	}
	if customizer, ok := parent.(SecureConfig); ok {
		customizer.SecureConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Secure) Handler() echo.MiddlewareFunc {
	return echomw.SecureWithConfig(*this.cfg)
}
