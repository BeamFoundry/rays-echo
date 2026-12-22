---
title: "Global & Path Filters"
weight: 1
---

# Global & Path Filters (`EchoPathFilter`)

`EchoPathFilter` is a `Component` stereotype for attaching middlewares globally or to a URL path prefix before controllers and security chains run.

## Global Filters (`app.Use` & `app.Pre`)

Omit `RequestMapping` to register middlewares globally on the target `*echo.Echo`:

- Middlewares implementing `EchoPreHandler` (`Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) are registered via `app.Pre(...)` before routing.
- All other `EchoHandler` and `EchoFilterHandler` middlewares are registered via `app.Use(...)`.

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
