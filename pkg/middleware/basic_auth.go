package middleware

import (
	"crypto/subtle"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// BasicAuthSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BasicAuth], to indicate when to skip this middleware.
//
// Please see the [basicauth] middleware documentation.
//
// [basicauth]: https://echo.labstack.com/docs/middleware/basic-auth
type BasicAuthSkipper interface {
	BasicAuthSkipper() echomw.Skipper
}

// BasicAuthValidator is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BasicAuth], to supply a custom credential validation callback.
//
// Please see the [basicauth] middleware documentation.
//
// [basicauth]: https://echo.labstack.com/docs/middleware/basic-auth
type BasicAuthValidator interface {
	BasicAuthValidator() echomw.BasicAuthValidator
}

// BasicAuthConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [BasicAuth], to review and customize the [*echomw.BasicAuthConfig].
//
// Please see the [basicauth] middleware documentation.
//
// [basicauth]: https://echo.labstack.com/docs/middleware/basic-auth
type BasicAuthConfig interface {
	BasicAuthConfig(config *echomw.BasicAuthConfig)
}

type basicAuthConfigurationProperties struct {
	users             map[string]*string
	realm             string
	allowedCheckLimit uint
}

type basicAuthConfig struct {
	basicauth basicAuthConfigurationProperties
}

var _, _ = any(&EchoMwConfig[basicAuthConfig]{}).(Stereotype)

func (this *basicAuthConfig) Config() echomw.BasicAuthConfig {
	users := map[string]string{}
	for u, p := range this.basicauth.users {
		if p != nil {
			users[u] = *p
		}
	}

	realm := this.basicauth.realm
	if realm == "" {
		realm = "Restricted"
	}

	config := echomw.BasicAuthConfig{
		Realm:             realm,
		AllowedCheckLimit: this.basicauth.allowedCheckLimit,
		Validator: func(_ *echo.Context, username, password string) (bool, error) {
			expected, ok := users[username]
			if !ok {
				return false, nil
			}
			return subtle.ConstantTimeCompare([]byte(password), []byte(expected)) == 1, nil
		},
	}
	return config
}

// [BasicAuth] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's BasicAuth middleware.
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
//		BasicAuth
//	}
//
//	func (this *ApiController) BasicAuthConfig(config *middleware.BasicAuthConfig) {
//		config.Realm = "Admin"
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [BasicAuthSkipper], [BasicAuthValidator], and [BasicAuthConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					basicauth:
//						users:
//							admin: null # Users with null passwords are ignored.
//						realm: "Restricted"
//						allowedCheckLimit: 1
//
// [basicauth]: https://echo.labstack.com/docs/middleware/basic-auth
type BasicAuth struct {
	PreAuthenticationFilter
	config *EchoMwConfig[basicAuthConfig] `@:"Inject"`
	cfg    *echomw.BasicAuthConfig
}

var (
	_ EchoHandler            = &BasicAuth{}
	_ InnerBeamPostConstruct = &BasicAuth{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *BasicAuth) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(BasicAuthSkipper); ok {
		this.cfg.Skipper = skipper.BasicAuthSkipper()
	}
	if validator, ok := parent.(BasicAuthValidator); ok {
		this.cfg.Validator = validator.BasicAuthValidator()
	}
	if customizer, ok := parent.(BasicAuthConfig); ok {
		customizer.BasicAuthConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *BasicAuth) Handler() echo.MiddlewareFunc {
	return echomw.BasicAuthWithConfig(*this.cfg)
}
