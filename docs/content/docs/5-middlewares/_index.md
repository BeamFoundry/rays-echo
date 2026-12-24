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
import (
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	. "github.com/BeamFoundry/rays/pkg/web"
)

type ApiController struct {
	EchoController
	RequestMapping `Path:"/api"`
	CORS
	RequestLogger
}

func (this *ApiController) CorsConfig(cfg *echomw.CORSConfig) {
	cfg.AllowOrigins = []string{"https://example.com"}
}
```

- **YAML Defaults**: Every middleware reads its defaults from `rays.echo.servers.<server>.<middleware>` (with automatic fallback to `"primary"`).
- **Non-YAML Properties**: Every callback, store, skipper, or interface property has a dedicated interface on the parent struct, plus a `<Name>Config` interface to review/modify the full Echo config struct.
- **Ordering**:
  - `EchoPreHandler` (`Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) runs via `app.Pre(...)` on global and path-scoped `EchoPathFilter`s.
  - `EchoPreTxHandler` (`Otel`) runs before `TransactionManager` context binding at its registration scope: on a global `EchoPathFilter` it precedes the server's global transaction binding (and `SecurityFilterChain`), whereas on an `EchoController` with handler methods it runs after security and re-binds `TransactionManager` for controller and repository work (earlier security work — and methodless path-mapped controllers — do not receive controller-scoped transaction rebinding).
  - `EchoPostSecurityHandler` (`Proxy`, `Static`) runs **after** `SecurityFilterChain` so authorization executes before terminal handlers can answer or forward requests.
  - `PreAuthenticationFilter` (`BasicAuth`, `KeyAuth`) and `PostAuthorisationFilter` (`Session`, `Csrf`) are skipped automatically when `rays-web-security` `HttpSecurity` is active on the server.
