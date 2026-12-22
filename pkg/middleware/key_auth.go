package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// KeyAuthSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [KeyAuth], to indicate when to skip this middleware.
//
// Please see the [keyauth] middleware documentation.
//
// [keyauth]: https://echo.labstack.com/docs/middleware/key-auth
type KeyAuthSkipper interface {
	KeyAuthSkipper() echomw.Skipper
}

// KeyAuthValidator is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [KeyAuth], to validate the extracted API key.
//
// Please see the [keyauth] middleware documentation.
//
// [keyauth]: https://echo.labstack.com/docs/middleware/key-auth
type KeyAuthValidator interface {
	KeyAuthValidator() echomw.KeyAuthValidator
}

// KeyAuthErrorHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [KeyAuth], to customize error handling when key extraction or validation fails.
//
// Please see the [keyauth] middleware documentation.
//
// [keyauth]: https://echo.labstack.com/docs/middleware/key-auth
type KeyAuthErrorHandler interface {
	KeyAuthErrorHandler() echomw.KeyAuthErrorHandler
}

// KeyAuthConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [KeyAuth], to review and customize the [*echomw.KeyAuthConfig].
//
// Please see the [keyauth] middleware documentation.
//
// [keyauth]: https://echo.labstack.com/docs/middleware/key-auth
type KeyAuthConfig interface {
	KeyAuthConfig(config *echomw.KeyAuthConfig)
}

type keyAuthConfigurationProperties struct {
	keyLookup              string
	allowedCheckLimit      uint
	continueOnIgnoredError bool
}

type keyAuthConfig struct {
	keyauth keyAuthConfigurationProperties
}

var _, _ = any(&EchoMwConfig[keyAuthConfig]{}).(Stereotype)

func (this *keyAuthConfig) Config() echomw.KeyAuthConfig {
	config := echomw.DefaultKeyAuthConfig
	if this.keyauth.keyLookup != "" {
		config.KeyLookup = this.keyauth.keyLookup
	}
	if this.keyauth.allowedCheckLimit > 0 {
		config.AllowedCheckLimit = this.keyauth.allowedCheckLimit
	}
	config.ContinueOnIgnoredError = this.keyauth.continueOnIgnoredError
	return config
}

// [KeyAuth] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's KeyAuth middleware.
//
// NOTE: This middleware is marked with [PreAuthenticationFilter]. As such, it is
// automatically skipped when an HttpSecurity chain from rays-web-security is active
// for the server.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		KeyAuth
//	}
//
//	func (this *ApiController) KeyAuthValidator() middleware.KeyAuthValidator {
//		return func(c *echo.Context, key string, source middleware.ExtractorSource) (bool, error) {
//			return subtle.ConstantTimeCompare([]byte(key), []byte("secret")) == 1, nil
//		}
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [KeyAuthSkipper], [KeyAuthValidator], [KeyAuthErrorHandler], and [KeyAuthConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					keyauth:
//						keyLookup: "header:Authorization:Bearer "
//						allowedCheckLimit: 1
//						continueOnIgnoredError: false
//
// [keyauth]: https://echo.labstack.com/docs/middleware/key-auth
type KeyAuth struct {
	PreAuthenticationFilter
	config *EchoMwConfig[keyAuthConfig] `@:"Inject"`
	cfg    *echomw.KeyAuthConfig
}

var (
	_ EchoHandler            = &KeyAuth{}
	_ InnerBeamPostConstruct = &KeyAuth{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *KeyAuth) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(KeyAuthSkipper); ok {
		this.cfg.Skipper = skipper.KeyAuthSkipper()
	}
	if validator, ok := parent.(KeyAuthValidator); ok {
		this.cfg.Validator = validator.KeyAuthValidator()
	}
	if errHandler, ok := parent.(KeyAuthErrorHandler); ok {
		this.cfg.ErrorHandler = errHandler.KeyAuthErrorHandler()
	}
	if customizer, ok := parent.(KeyAuthConfig); ok {
		customizer.KeyAuthConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *KeyAuth) Handler() echo.MiddlewareFunc {
	return echomw.KeyAuthWithConfig(*this.cfg)
}
