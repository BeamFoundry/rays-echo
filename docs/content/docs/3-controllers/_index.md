---
title: "Controllers & Routing"
weight: 3
bookCollapseSection: false
---

# Controllers & Routing

## `EchoController` & `RequestMapping`

Embed `EchoController` (or `Controller` in single-framework applications) in a struct to turn it into a Rays-managed controller Beam:

- **Struct-level `RequestMapping`**: Optional `Path:"/prefix"` mounts all methods in an `echo.Group("/prefix")`.
- **Method-level `RequestMapping`**: Declared inside an anonymous first parameter struct (`Path:"/:id" Method:"GET"`). Supported HTTP methods: `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, `DELETE`, `CONNECT`, `OPTIONS`, `TRACE`, `QUERY`, and `ALL` (mapped via `Any`).

## Supported Handler & Factory Signatures

| Variant | Method Signature (after optional anonymous struct) | Notes |
| :--- | :--- | :--- |
| Canonical | `func(*echo.Context) error` | Zero-reflection bound call when unannotated; stack-allocated call when annotated |
| Canonical void | `func(*echo.Context)` | Wrapped to return `nil` |
| Standard HTTP func | `func(http.ResponseWriter, *http.Request)` | Wrapped via `echo.WrapHandler` |
| Standard HTTP handler factory | `func() http.Handler` / `func() http.HandlerFunc` | Called once at startup |
| Annotated factories | `func(_ struct{...}) echo.HandlerFunc`, `func(_ struct{...}) func(*echo.Context)`, `func(_ struct{...}) func(http.ResponseWriter, *http.Request)` | Called once at startup for zero per-request reflection overhead |

## Embedded Middlewares & `EchoFilterHandler`

Embed any `EchoHandler` (e.g. `RequestLogger`, `CORS`) or `EchoFilterHandler` (`Filter(http.Handler) http.Handler`, adapted via `echo.WrapMiddleware`) on the controller struct or method annotation struct. If a method embeds the same middleware type as its controller, the method instance overrides the controller instance for that route.

Middlewares implementing `EchoPreTxHandler` (such as `Otel`) run before `TransactionManager` context binding at their registration scope. When `HttpSecurity` and `TransactionManager` are both active, the server installs a global transaction binding before `SecurityFilterChain` (and before controller-scoped middleware runs). Controller-scoped `EchoPreTxHandler` middlewares then re-bind `TransactionManager` with their enriched request context so controller, service, and repository work inherits the active trace span, while earlier security filter work does not receive the controller's span (embed `Otel` on a global `EchoPathFilter` if security work should also run inside the span).

## Controller-Level Error Handling (`EchoErrorHandler`)

Implement `EchoErrorHandler` on any `EchoController` to handle errors produced by that controller's routes and middlewares:

```go
type ApiController struct {
	EchoController
	RequestMapping `Path:"/api"`
	logger         Logging `@:"Inject"`
}

func (this *ApiController) ErrorHandler() echo.HTTPErrorHandler {
	return func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		var sc echo.HTTPStatusCoder
		if errors.As(err, &sc) && sc.StatusCode() != 0 {
			code = sc.StatusCode()
		}
		this.logger.Error("API request failed", "error", err, "status", code)
		_ = c.JSON(code, map[string]string{"error": http.StatusText(code)})
	}
}
```

### Resolution Precedence

1. **Controller `EchoErrorHandler`** (when implemented and non-nil).
2. **Server `EchoConfig`** (`config.HTTPErrorHandler`).
3. **Echo v5 Default** (`echo.DefaultHTTPErrorHandler(false)`).

Unmatched `404` routes, controllers returning `nil` from `ErrorHandler()`, and controllers not implementing `EchoErrorHandler` always fall back to tiers 2 and 3. Methodless controllers with middlewares scope their `EchoErrorHandler` strictly to their own middlewares without hijacking downstream routes or `404`s.

## Multi-Server Targeting & Testing (`EchoServer` & `EchoAppProvider`)

Annotate controllers with `EchoServer` (`Name:"admin"`) to attach them to secondary servers defined under `rays.echo.servers.<name>`. In tests, retrieve the configured `*echo.Echo` using `EchoAppProvider.Provide`:

```go
provider := GetBeamScopedInstance[EchoAppProvider]()
app, err := provider.Provide(reflect.TypeFor[*ApiController]())
```
