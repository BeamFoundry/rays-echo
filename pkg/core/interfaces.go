// Package core defines the base interfaces, stereotypes, and marker interfaces
// for integrating Echo v5 with the BeamFoundry Rays IoC framework.
package core

import (
	"io/fs"
	"net/http"
	"reflect"

	"github.com/labstack/echo/v5"

	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// EchoServer is a [core.Server] [core.BeamAttribute] scoped to Rays Echo servers.
//
// When embedded on a Beam (untagged or with a `Name:"<server>"` struct tag), it registers:
//   - the "EchoServer" attribute with value "<server>" (defaulting to "primary"), used by Rays Echo
//     components to group server-specific configuration, listeners, and filters; and
//   - the parent "Server" attribute with value "rays.echo.<server>", allowing framework-agnostic
//     modules such as rays-web-security to isolate Echo servers from other web frameworks.
//
// Example:
//
//	type ApiController struct {
//	  EchoController
//	  EchoServer     `Name:"api"`
//	  RequestMapping `Path:"/api"`
//	}
type EchoServer interface {
	Server
	_EchoServer()
}

// EchoController is a Stereotype marker interface representing an Echo Controller type.
//
// It is analogous to an [echo.Group]: it references a URL prefix via a [RequestMapping] marker
// interface, hosts embedded middlewares ([EchoHandler] and [EchoFilterHandler]), and defines
// HTTP endpoints via its exported methods.
//
// As with other Rays stereotypes, it supports dependency injection and post-construct
// initialization, and must be referenced with a type assertion so Go does not strip it.
//
// On methods defining endpoints, [RequestMapping] is declared in an anonymous struct as the
// first argument. That struct may also embed method-scoped middlewares ([EchoHandler] or
// [EchoFilterHandler]) and injected dependencies.
//
// NOTE: As with most components linked to [echo], it supports the [EchoServer] annotation to
// register the controller on a server other than the default "primary" configuration.
//
// Example:
//
//	type UserController struct {
//	  EchoController
//	  RequestMapping `Path:"/user"`
//	  RequestLogger
//	  userRepository UserRepository `@:"Inject"`
//	}
//
//	// UserDetails handles POST /user/details.
//	func (this *UserController) UserDetails(
//	  _ struct {
//	    RequestMapping `Path:"/details" Method:"POST"`
//	  },
//	  c *echo.Context,
//	) error {
//	  return c.NoContent(http.StatusOK)
//	}
type EchoController interface {
	Controller
	_EchoController()
}

// EchoPathFilter is a Stereotype marker interface representing a specialized Component type
// that applies middlewares globally or to a URL path prefix on an [*echo.Echo] instance.
//
// Middlewares are embedded as struct fields implementing [EchoHandler] (or [EchoPreHandler]
// for pre-routing middlewares) and/or [EchoFilterHandler], and are configured
// by implementing their customization interfaces on the filter struct.
//
// NOTE: Supports the [EchoServer] annotation to target a server other than "primary".
//
// NOTE: Without a [RequestMapping] `Path`, embedded [EchoPreHandler] middlewares are registered
// via [echo.Echo.Pre] and all other middlewares via [echo.Echo.Use].
//
// NOTE: With a [RequestMapping] `Path` (and optional `Method`), embedded middlewares are wrapped
// in a path/method guard and registered via [echo.Echo.Pre] (for [EchoPreHandler]) or
// [echo.Echo.Use] (for all other middlewares) so they execute only for matching requests.
//
// Example:
//
//	type ApiPathFilter struct {
//	  EchoPathFilter
//	  RequestMapping `Path:"/api"`
//	  CORS
//	}
type EchoPathFilter interface {
	Component
	_EchoPathFilter()
}

// EchoAppProvider is an interface to the internal service that defines, customizes, starts,
// and shuts down [*echo.Echo] server instances.
//
// It is primarily injected into controllers and retrieved in tests via GetBeamScopedInstance.
//
// Example:
//
//	appProvider := GetBeamScopedInstance[EchoAppProvider]()
//	app, err := appProvider.Provide(reflect.TypeFor[*MyController]())
type EchoAppProvider interface {
	// Provide returns the [*echo.Echo] instance associated with the given controller type.
	//
	// The parameter should be the [reflect.Type] of an [EchoController] struct pointer
	// (e.g., reflect.TypeFor[*MyController]()). If the type embeds an [EchoServer] (or
	// legacy [core.Server]) annotation, Provide resolves the [*echo.Echo] configured for
	// that server name; otherwise it returns the default "primary" server. If the annotated
	// server name is not configured, Provide returns nil and an InvalidServerName [Error].
	Provide(controllerType reflect.Type) (*echo.Echo, Error)

	// Shutdown gracefully shuts down all started Echo server instances.
	Shutdown() Error
}

// EchoConfig is an interface a [Component] may implement to customize the [*echo.Config]
// passed to [echo.NewWithConfig] when creating an [*echo.Echo] instance.
//
// NOTE: Supports the [EchoServer] annotation to target a server other than "primary".
type EchoConfig interface {
	EchoConfig(*echo.Config)
}

// EchoErrorHandler is an optional interface that an [EchoController] may implement to provide
// a custom [echo.HTTPErrorHandler] scoped to the routes and middlewares registered by that
// controller.
//
// When an error is returned while handling a request routed to a controller implementing
// EchoErrorHandler, its ErrorHandler() takes precedence over any server-level HTTPErrorHandler
// configured via [EchoConfig] and over [echo.DefaultHTTPErrorHandler].
//
// If ErrorHandler() returns nil, or for routes belonging to controllers that do not implement
// EchoErrorHandler (or unmatched routes), error handling falls back to the [EchoConfig]
// HTTPErrorHandler if defined, or to [echo.DefaultHTTPErrorHandler].
//
// Example:
//
//	type ApiController struct {
//	  EchoController
//	  RequestMapping `Path:"/api"`
//	}
//
//	func (this *ApiController) ErrorHandler() echo.HTTPErrorHandler {
//	  return func(c *echo.Context, err error) {
//	    code := http.StatusInternalServerError
//	    var sc echo.HTTPStatusCoder
//	    if errors.As(err, &sc) && sc.StatusCode() != 0 {
//	      code = sc.StatusCode()
//	    }
//	    this.logger.Error("API request failed", "error", err, "status", code)
//	    _ = c.JSON(code, map[string]string{"error": http.StatusText(code)})
//	  }
//	}
type EchoErrorHandler interface {
	// ErrorHandler returns the [echo.HTTPErrorHandler] used to process errors produced by
	// this controller's routes and middlewares.
	ErrorHandler() echo.HTTPErrorHandler
}

// EchoStartConfig is an interface a [Component] may implement to customize the
// [*echo.StartConfig] used to start an [*echo.Echo] server.
//
// NOTE: Supports the [EchoServer] annotation to target a server other than "primary".
// Implementations may also implement rays-web-security's certs.ServerTLSProvider or
// certs.ServerTLSCustomizer to configure TLS.
type EchoStartConfig interface {
	EchoStartConfig(*echo.StartConfig)
}

// EchoTemplateFS is an optional interface a [Component] may implement to provide an [fs.FS]
// (such as an [embed.FS] or [os.DirFS]) to the auto-configured HTML template engine.
//
// NOTE: Supports the [EchoServer] annotation to target a server other than "primary".
type EchoTemplateFS interface {
	TemplateFS() fs.FS
}

// EchoHandler is the interface a native Echo middleware must implement to be embedded in an
// [EchoController], [EchoPathFilter], or controller method annotation struct.
//
// NOTE: Built-in Echo v5 middlewares are already adapted as embeddable structs in pkg/middleware.
type EchoHandler interface {
	Handler() echo.MiddlewareFunc
}

// EchoPreTxHandler is an optional marker interface that an [EchoHandler] (such as
// OpenTelemetry tracing middleware) may implement to indicate that it enriches the request
// context and must execute before transaction context binding.
type EchoPreTxHandler interface {
	EchoHandler
	PreTxBinding()
}

// EchoPreHandler is an optional marker interface that an [EchoHandler] (such as Rewrite,
// Redirect, AddTrailingSlash, RemoveTrailingSlash, or MethodOverride) may implement to
// indicate that it must be registered via [echo.Echo.Pre] (before routing) when embedded
// on an [EchoPathFilter].
type EchoPreHandler interface {
	EchoHandler
	PreRouting()
}

// EchoPostSecurityHandler is an optional marker interface that a terminal [EchoHandler]
// (such as Proxy or Static) may implement to indicate that when embedded on an
// [EchoPathFilter], it must be registered after the rays-web-security filter chain so
// protected paths are authorized before the middleware can answer or forward requests.
type EchoPostSecurityHandler interface {
	EchoHandler
	PostSecurity()
}

// EchoFilterHandler is the interface describing a standard net/http middleware function that
// wraps an [http.Handler] and is adapted into Echo via [echo.WrapMiddleware].
//
// Unlike FiberFilterHandler, EchoFilterHandler is supported on [EchoPathFilter],
// [EchoController], and controller method annotation structs.
type EchoFilterHandler interface {
	Filter(http.Handler) http.Handler
}

// SessionStoreEngine is the interface a [sessions.Store] driver adapter implements to be
// discovered and managed by [SessionStoreProvider].
//
// NOTE: The driver name is taken from the Beam's Qualifier annotation.
type SessionStoreEngine interface {
	Store(instance string) (sessions.Store, Error)
}

// SessionStoreProvider is the interface of the internal [Service] that discovers
// [SessionStoreEngine] drivers and supplies configured [sessions.Store] instances to middlewares.
//
// Each session store driver registers a default instance named "primary". Middleware
// configuration accepts "" / "default" (the configured primary driver), "<driver>"
// (resolving "<driver>:primary"), or "<driver>:<instance>" (for example, "memory:primary",
// "cookie:primary", or "filesystem:primary").
type SessionStoreProvider interface {
	Provide(name string) (sessions.Store, Error)
}
