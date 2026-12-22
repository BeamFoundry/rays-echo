---
title: "Middlewares"
weight: 5
bookCollapseSection: true
---

# Echo v5 Middlewares (`pkg/middleware`)

All Echo v5 middlewares are exposed as embeddable structs in `github.com/BeamFoundry/rays-echo/pkg/middleware`.

## Embedding & Customization

Embed a middleware struct on an `EchoController`, `EchoPathFilter`, or method annotation struct:

```go
type ApiController struct {
	EchoController
	RequestMapping `Path:"/api"`
	CORS
	RequestLogger
}

func (this *ApiController) CorsConfig(cfg *middleware.CORSConfig) {
	cfg.AllowOrigins = []string{"https://example.com"}
}
```

- **YAML Defaults**: Every middleware reads its defaults from `rays.echo.servers.<server>.<middleware>` (with automatic fallback to `"primary"`).
- **Non-YAML Properties**: Every callback, store, skipper, or interface property has a dedicated interface on the parent struct, plus a `<Name>Config` interface to review/modify the full Echo config struct.
- **Ordering**:
  - `EchoPreHandler` (`Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) runs via `app.Pre(...)` on global `EchoPathFilter`s.
  - `EchoPreTxHandler` (`Otel`) runs before `TransactionManager` context binding.
  - `PreAuthenticationFilter` (`BasicAuth`, `KeyAuth`) and `PostAuthorisationFilter` (`Session`, `Csrf`) are skipped automatically when `rays-web-security` `HttpSecurity` is active on the server.
