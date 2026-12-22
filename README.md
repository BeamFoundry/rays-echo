# BeamFoundry Rays Echo

**This is an extract of the full documentation available at [rays.bfdy.dev](https://rays.bfdy.dev/rays-echo/).**

**Rays Echo** seamlessly integrates the [Echo v5](https://echo.labstack.com/) web framework (`github.com/labstack/echo/v5`) with the **BeamFoundry Rays** IoC Container (`github.com/BeamFoundry/rays`).

By bringing Echo v5 into the Rays IoC ecosystem, you can build clean, testable web services with dependency-injected controllers, declarative routing, YAML-configured middlewares, Gorilla session store drivers, HTML templates, i18n-aware validation, OpenTelemetry tracing, and full `rays-web-security` integration.

## Installation

```bash
go get github.com/BeamFoundry/rays-echo
```

For optional OpenTelemetry support:

```bash
go get github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel
```

## Quickstart

Blank-import `github.com/BeamFoundry/rays-echo` in your `main.go` alongside `github.com/BeamFoundry/rays`:

```go
package main

import (
	"os"

	"github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	_ "myrepo/myapp/pkg/controllers"
)

func main() {
	ctx := rays.ApplicationContext()
	if err := ctx.Initialize(); err != nil {
		err.LogErrorWithStackTrace()
		os.Exit(1)
	}
	ctx.Run()
}
```

## Controllers and Routing

Embed `EchoController` (`pkg/core`) and use `RequestMapping` (`rays/pkg/web`) to declare route groups, endpoints, dependency injection, and embedded middlewares:

```go
package controllers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/web"
)

type UserController struct {
	EchoController
	RequestMapping `Path:"/api/users"`
	RequestLogger
	userService *UserService `@:"Inject"`
	logger      Logging      `@:"Inject"`
}

var _, _ = any(&UserController{}).(Stereotype)

// GetUser handles GET /api/users/:id.
func (this *UserController) GetUser(
	_ struct {
		RequestMapping `Path:"/:id" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.JSON(http.StatusOK, this.userService.FindByID(c.Param("id")))
}

// Health uses an annotated factory method for zero per-request reflection overhead.
func (this *UserController) Health(
	_ struct {
		RequestMapping `Path:"/health" Method:"GET"`
	},
) echo.HandlerFunc {
	return func(c *echo.Context) error {
		return c.String(http.StatusOK, "ok")
	}
}
```

### Controller-Level Error Handling (`EchoErrorHandler`)

Implement `EchoErrorHandler` on any `EchoController` to scope a custom `echo.HTTPErrorHandler` to that controller's routes and middlewares. Errors fall back in order: controller `EchoErrorHandler` → server `EchoConfig.HTTPErrorHandler` → `echo.DefaultHTTPErrorHandler(false)`.

```go
func (this *UserController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		var sc echo.HTTPStatusCoder
		if errors.As(err, &sc) && sc.StatusCode() != 0 {
			code = sc.StatusCode()
		}
		this.logger.Error("User API error", "error", err, "status", code)
		_ = c.JSON(code, map[string]string{"error": http.StatusText(code)})
	}
}
```

### Accessing `*echo.Echo` in Tests (`EchoAppProvider`)

```go
provider := GetBeamScopedInstance[EchoAppProvider]()
app, err := provider.Provide(reflect.TypeFor[*UserController]())
```

## Path Filters & Multi-Server / Multi-Framework Support

- Embed `EchoPathFilter` to apply global (`app.Use`), pre-routing (`EchoPreHandler` → `app.Pre`), or path/method-scoped middlewares, including standard `net/http` middlewares via `EchoFilterHandler` (`echo.WrapMiddleware`).
- Embed `EchoServer` (`Name:"api"`) to target additional Echo servers configured under `rays.echo.servers.<name>` and to isolate Echo controllers and `HttpSecurity` chains when coexisting with `rays-fiber` in the same application.

## Configuration

Default configuration is embedded automatically and can be overridden in your application's YAML files:

```yaml
rays:
  echo:
    servers:
      primary:
        address: ":1323"
        start:
          gracefulTimeout: 10s
        template:
          enabled: true
          directory: "./views"
          extension: ".html"
          contextKeys: ["Csrf"]
    sessions:
      primary: memory # memory | cookie | filesystem
```

Customize `*echo.Config` and `*echo.StartConfig` via components implementing `EchoConfig` and `EchoStartConfig` (with TLS support via `rays-web-security/pkg/certs`).

## Middlewares & OpenTelemetry

Built-in Echo v5 middleware adapters live in `pkg/middleware`: `Session`, `Csrf`, `BasicAuth`, `KeyAuth`, `RequestLogger`, `Recover`, `CORS`, `RequestID`, `Secure`, `ContextTimeout`, `Gzip`, `Decompress`, `BodyLimit`, `BodyDump`, `RateLimiter`, `Static`, `Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`, and `Proxy`.

Optional OpenTelemetry tracing & metrics live in the `pkg/middleware/extras/otel` sub-module (wrapping `github.com/labstack/echo-otel/v5`), automatically integrating with `rays-otel` and `TransactionManager` (`PreTxBinding`).

## Sessions, HTML Templates, Validation & Security

- **Sessions (`pkg/sessions`)**: Powered by `github.com/gorilla/sessions` with configurable `memory` (default, no encryption keys), `cookie`, and `filesystem` drivers. Note that all Echo servers share the primary session store by default (enabling shared authentication across listeners); configure distinct named store instances or `cookieName` values per server if you need isolated authentication realms. Note also that stateless `cookie` sessions cannot revoke previously copied cookies server-side on logout.
- **HTML Templates (`pkg/template/html`)**: Echo v5 `echo.Renderer` supporting Go `{{block}}`/`{{define}}`/`{{template}}` layouts, nested layouts, partials, `EchoTemplateFS` (`embed.FS`), `html.TemplateConfig`, and automatic `rays/pkg/web.FuncMapper` (`LocaleFuncMap`) discovery.
- **Validation**: Ships with a fallback `go-playground/validator/v10` `echo.Validator` per server that automatically yields to `rays/pkg/i18n.MessageSourceValidator`, per-server `EchoServer` validator Beams, or explicit `EchoConfig` overrides.
- **Security (`rays-web-security`)**: Automatic `SecurityEngine` registration when Echo is active, CSRF + Gorilla session integration, `PreAuthenticationFilter` (`BasicAuth`, `KeyAuth`) and `PostAuthorisationFilter` (`Session`, `Csrf`) deduplication, and `EchoServer` isolation for multi-framework projects.

## License

See [LICENSE](./LICENSE).
