---
title: "Global & Path Filters"
weight: 1
---

# Global & Path Filters (`EchoPathFilter`)

`EchoPathFilter` is a `Component` stereotype for attaching middlewares globally or to a URL path prefix.

Ordinary `EchoPathFilter` middlewares run **before** `SecurityFilterChain` and controllers. Terminal middlewares that implement `EchoPostSecurityHandler` (`Static` and `Proxy`) are registered **after** `SecurityFilterChain`, so security rules may reject unauthorized requests before either post-security handler runs.

## Global Filters (`app.Use` & `app.Pre`)

Omit `RequestMapping` to register middlewares globally on the target `*echo.Echo`:

- Middlewares implementing `EchoPreHandler` (`Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) are registered via `app.Pre(...)` before routing (supported on both global and path-scoped `EchoPathFilter`s).
- Middlewares implementing `EchoPostSecurityHandler` (`Static`, `Proxy`) are registered via `app.Use(...)` **after** `SecurityFilterChain`.
- All other `EchoHandler` and `EchoFilterHandler` middlewares are registered via `app.Use(...)` **before** `SecurityFilterChain` — **except** security-marker middlewares (`BasicAuth`, `KeyAuth`, `Session`, and `Csrf`), which `DefaultEchoAppProvider` removes when `HttpSecurity` is active on that server so they do not conflict with the security chain. For example, a permit-all `HttpSecurity` chain will return `200` without enforcing an embedded `BasicAuth` filter. See [Security Integration](/rays-echo/docs/3-controllers/2-security-integration/) for details.

```go
type GlobalFilter struct {
	EchoPathFilter
	RemoveTrailingSlash
	RequestLogger
	Recover
}

var _, _ = any(&GlobalFilter{}).(Stereotype)
```

## Path- and Method-Scoped Filters

Add `RequestMapping` with `Path` (and optional `Method`) to guard execution to matching request paths (segment-boundary prefix matching) and HTTP methods:

```go
type ApiFilter struct {
	EchoPathFilter
	RequestMapping `Path:"/api" Method:"POST"`
	BodyLimit
}

var _, _ = any(&ApiFilter{}).(Stereotype)
```

Use `EchoServer` (`Name:"api"`) on any `EchoPathFilter` to target a non-primary server.
