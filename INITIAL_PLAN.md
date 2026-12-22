# Implementation Plan — `github.com/BeamFoundry/rays-echo`

This plan outlines the architecture, packages, interfaces, documentation, build/quality-gate tooling (`Makefile` + `scripts/` + `AGENTS.md`), release automation, and verification strategy to build **`github.com/BeamFoundry/rays-echo`**, providing `Controller`, path-filter, middleware, session store driver, OpenTelemetry, per-controller error handling, validation (`rays/pkg/i18n`), HTML template configuration, multi-framework coexistence, and `rays-web-security` integration for **`github.com/BeamFoundry/rays`** (`v0.6.0-rc.1`) using **Echo v5** (`github.com/labstack/echo/v5`), aligned with the current workspace versions of `rays`, `rays-web-security` (`feat/multi-web-framework`), and `rays-fiber` (`feat/multi-framework-adaptation`).

---

## 1. Dependencies, Workspace & Repository Setup

- **`go.mod`** (root module `github.com/BeamFoundry/rays-echo`):
  - `github.com/BeamFoundry/rays v0.6.0-rc.1`
  - `github.com/BeamFoundry/rays-web-security v0.4.0` (resolved locally via parent `go.work` to `feat/multi-web-framework`, which provides `SecurityEngine`, `DefaultSecurityEngine`, `SecurityFilterChain.HasHttpSecurity`, and `SecurityFilterChain.Initialize(...) Error`)
  - `github.com/labstack/echo/v5` (latest `v5.4.x`)
  - `github.com/gorilla/sessions v1.4.0` (used directly — `v1.4.0` uses `r.Context()` natively without `gorilla/context` or `echo-contrib`)
  - `github.com/go-playground/validator/v10` (for default `echo.Validator` fallback & `rays/pkg/i18n` integration)
  - `github.com/onsi/ginkgo/v2`, `github.com/onsi/gomega`
  - No `replace` directives; local development resolves against the parent `go.work` workspace (which already includes `./rays-echo`, `./rays`, `./rays-web-security`, `./rays-fiber`, `./rays-otel`, etc.).
- **OpenTelemetry Sub-Module** (`pkg/middleware/extras/otel/go.mod`):
  - Separate Go module `github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel` (matching `rays-fiber/pkg/middleware/contrib/otel/go.mod`, placed under `extras` since `github.com/labstack/echo-otel/v5` is an official LabStack module rather than a third-party contrib).
  - Requires `github.com/BeamFoundry/rays v0.6.0-rc.1`, `github.com/BeamFoundry/rays-echo` (tagged with `// x-release-please-version`), `github.com/labstack/echo/v5`, `github.com/labstack/echo-otel/v5`, and `go.opentelemetry.io/otel{,/metric,/trace}`.
  - Add `./rays-echo/pkg/middleware/extras/otel` to parent `go.work`.
- **`.golangci.yml`**:
  - Replace leftover Fiber entries (`github.com/gofiber/fiber/*`, `github.com/valyala/fasthttp`) in `wrapcheck.ignore-package-globs` and `formatters.settings.gci.sections` with `github.com/labstack/echo/*`, `github.com/labstack/echo-otel/*`, and `github.com/gorilla/sessions`.
- **`Makefile` & `scripts/` (Imported from `rays/Makefile`)**:
  - Import `rays`'s self-documenting `Makefile` (`.DEFAULT_GOAL := help`, `.NOTPARALLEL:`) together with **`scripts/check-coverage.awk`** (exact 100% statement coverage check without `%.1f%%` rounding) and **`scripts/release-preflight.sh`** (dual-branch `main`/`next` release preflight enforcing clean tree, remote sync, `git cherry` + `-x` trailers, `go.mod` non-regression, `check`, `build-check`, and `vulncheck`).
  - Categorized targets:
    - **General**: `help`, `all` (`check`), `validate` (`pre-commit` → `vet` → `mod-check` → `lint` → silent `test`), `clean`
    - **Pre-commit (Mutating)**: `fix` (`go fix ./...`), `fmt` (`golangci-lint fmt ./...`), `tidy` (`go mod tidy`), `pre-commit` (`fix` → `fmt`)
    - **Quality Gates (Read-Only)**: `vet`, `fmt-check` (`golangci-lint fmt --diff`), `fix-check` (`go fix -diff`), `mod-check` (`GOWORK=off go mod verify` + `go mod tidy -diff`), `lint` (`golangci-lint run`), `test` (`$(GINKGO) run --race --covermode=atomic --coverprofile=...` + `scripts/check-coverage.awk`), `build-check` (`CGO_ENABLED=0` cross-compile for `linux/amd64`, `darwin/arm64`, `windows/amd64` + `-tags=benchmark` compile check), `vulncheck` (`govulncheck`), `check` (`vet` → `fmt-check` → `fix-check` → `mod-check` → `lint` → `test`)
    - **Release Preflight (Read-Only)**: `prerelease`, `release`
    - **Informative (Non-Gating)**: `benchmark`, `coverage` (auto-regenerates if stale and runs `go tool cover -func`), `deps-outdated`
  - Adapt `rays`'s `Makefile` for `rays-echo`:
    - Remove `rays`-specific `./internal/container/...` test invocation from `build-check`.
    - Run quality/formatting/lint/test/coverage gates across both the root module and the `pkg/middleware/extras/otel` sub-module (excluding `docs/go.mod`), using `scripts/check-coverage.awk` to enforce exact 100% statement coverage in both modules.
- **`AGENTS.md`**:
  - Add a root `AGENTS.md` modeled after `rays/AGENTS.md` explaining the `rays-echo` framework architecture, stereotypes, interfaces, multi-framework coexistence, middlewares, sessions, templates, validation, testing conventions, and full `Makefile` target & dual-branch release workflow usage (see Section 9).
- **Autoconfig Package (`internal/autoconfig/`) & Root Entrypoint (`rays_echo.go`)**:
  - Following `rays v0.6.0-rc.1` and `rays-fiber`'s `feat/multi-framework-adaptation`, default YAML configuration files live under **`internal/autoconfig/config/`** (`echo.yaml`, `echoMiddleware.yaml`, `echoSessions.yaml` — lowercase-leading, no hyphens per Rays profile suffix rules) and are embedded & registered in `internal/autoconfig/autoconfig.go` via `rays.ApplicationContext().AddDefaultConfigFS(configFS)`.
  - `internal/autoconfig/autoconfig.go` also defines **`EchoAutoConfiguration`**, which conditionally registers `DefaultSecurityEngine{}.New("rays.echo")` only when the Echo stack is active (at least one `EchoControllerConfig`, mapped `EchoPathFilter`, or `EchoServer`-annotated `*HttpSecurity` is registered); otherwise it returns `nil` so an inactive Echo stack never collides with `rays-fiber` when both modules are imported in the same binary.
  - Root `rays_echo.go` (`package rays_echo //nolint:revive`) has a full package docstring and blank-imports `internal/autoconfig`, `internal/controllers`, `pkg/core`, `pkg/middleware`, and `pkg/sessions`.

---

## 2. Package & Directory Layout

```text
rays-echo/
├── INITIAL_PLAN.md
├── AGENTS.md
├── Makefile
├── README.md
├── rays_echo.go
├── scripts/
│   ├── check-coverage.awk              # Exact 100% statement coverage gate (imported from rays)
│   └── release-preflight.sh            # Dual-branch main/next release preflight (imported from rays)
├── .github/
│   └── workflows/
│       ├── codecov.yml
│       ├── hugo.yml
│       ├── release.yml
│       ├── release-please-config.json
│       └── release-please-next-config.json
├── docs/
│   ├── go.mod                          # Hugo Book theme module
│   ├── hugo.toml                       # baseURL = 'https://rays.bfdy.dev/rays-echo/'
│   └── content/
│       ├── _index.md
│       └── docs/
│           ├── 1-introduction.md
│           ├── 2-quickstart.md
│           ├── 3-controllers/
│           │   ├── _index.md
│           │   ├── 1-global-filters.md
│           │   └── 2-security-integration.md
│           ├── 4-configuration.md
│           ├── 5-middlewares/
│           │   ├── _index.md
│           │   ├── 1-addtrailingslash.md ... 22-static.md
│           │   └── extras/
│           │       ├── _index.md
│           │       └── 1-otel.md
│           ├── 6-sessions/
│           │   ├── _index.md
│           │   ├── 1-memory.md
│           │   ├── 2-cookie.md
│           │   └── 3-filesystem.md
│           ├── 7-templates.md
│           └── 8-validation.md
├── pkg/
│   ├── core/
│   │   └── interfaces.go
│   ├── template/
│   │   └── html/
│   │       ├── html.go                 # Idiomatic Go html/template Echo Renderer (layouts, blocks, partials, include/toHTML)
│   │       ├── html_suite_test.go
│   │       ├── html_test.go
│   │       └── views/                  # Test template fixtures (layouts, nested layouts, partials, views)
│   ├── sessions/
│   │   ├── sessions.go                 # Blank-imports internal + drivers/{memory,gorilla}
│   │   ├── internal/
│   │   │   └── provider.go             # SessionStoreProviderService
│   │   └── drivers/
│   │       ├── memory/                 # In-module (no separate go.mod)
│   │       │   ├── memory.go           # MemoryStore, MemoryConfig, MemoryConfigOverride
│   │       │   └── internal/
│   │       │       └── memory.go       # MemoryAutoConfig (Qualifier:"memory")
│   │       └── gorilla/                # In-module (no separate go.mod)
│   │           ├── gorilla.go          # CookieStore & FilesystemStore config/override types
│   │           └── internal/
│   │               ├── cookie.go       # CookieAutoConfig (Qualifier:"cookie")
│   │               └── filesystem.go   # FilesystemAutoConfig (Qualifier:"filesystem")
│   ├── middleware/
│   │   ├── internal/
│   │   │   └── config.go               # EchoMwConfig[T] (uses DefaultTypeCache)
│   │   ├── samesite.go                 # YAML string -> http.SameSite helper
│   │   ├── session.go                  # PostAuthorisationFilter + gorilla/sessions middleware
│   │   ├── csrf.go                     # PostAuthorisationFilter + Echo v5 CSRF
│   │   ├── basic_auth.go               # PreAuthenticationFilter + Echo v5 BasicAuth
│   │   ├── key_auth.go                 # PreAuthenticationFilter + Echo v5 KeyAuth
│   │   ├── request_logger.go           # Echo v5 RequestLogger
│   │   ├── recover.go                  # Echo v5 Recover
│   │   ├── cors.go                     # Echo v5 CORS
│   │   ├── request_id.go               # Echo v5 RequestID
│   │   ├── secure.go                   # Echo v5 Secure
│   │   ├── context_timeout.go          # Echo v5 ContextTimeout
│   │   ├── gzip.go                     # Echo v5 Gzip
│   │   ├── decompress.go               # Echo v5 Decompress
│   │   ├── body_limit.go               # Echo v5 BodyLimit
│   │   ├── body_dump.go                # Echo v5 BodyDump
│   │   ├── rate_limiter.go             # Echo v5 RateLimiter (+ memory store config)
│   │   ├── static.go                   # Echo v5 Static
│   │   ├── rewrite.go                  # Echo v5 Rewrite (Pre-routing)
│   │   ├── redirect.go                 # Echo v5 Redirect variants (HTTPS/WWW/NonWWW)
│   │   ├── trailing_slash.go           # Echo v5 AddTrailingSlash & RemoveTrailingSlash (Pre-routing)
│   │   ├── method_override.go          # Echo v5 MethodOverride (Pre-routing)
│   │   ├── proxy.go                    # Echo v5 Proxy
│   │   └── extras/
│   │       └── otel/                   # Separate Go sub-module
│   │           ├── go.mod
│   │           ├── otel.go             # EchoHandler + EchoPreTxHandler wrapping labstack/echo-otel/v5
│   │           ├── otel_suite_test.go
│   │           └── otel_test.go
│   └── testing/
│       ├── client.go
│       ├── testdata/views/login.html
│       └── testing_suite_test.go
└── internal/
    ├── autoconfig/
    │   ├── autoconfig.go               # Embeds config/*.yaml + EchoAutoConfiguration.SecurityEngine
    │   ├── autoconfig_test.go
    │   └── config/
    │       ├── echo.yaml
    │       ├── echoMiddleware.yaml
    │       └── echoSessions.yaml
    ├── controllers/
    │   ├── app_config.go
    │   ├── app_provider.go
    │   ├── beam_provider.go
    │   ├── controller.go
    │   ├── controller_method.go
    │   ├── server_attribute.go         # EchoServerEvaluator (DerivedBeamAttributeEvaluator)
    │   ├── validator.go                # Default echo.Validator (ConditionalOnMissingBeam)
    │   └── utils.go                    # EchoServerPrefix, HasRequestMappingPath, HasMappedPathFilter, CopyPrivateToPublic
    └── security/
        ├── echo_security.go
        └── security_handler.go
```

---

## 3. Core Interfaces (`pkg/core/interfaces.go`)

Mirroring `rays-fiber/pkg/core/interfaces.go` (`feat/multi-framework-adaptation`) and adapted to Echo v5, with thorough Go docstrings and usage examples on every type:

| Interface | Embeds / Signature | Purpose |
| :--- | :--- | :--- |
| **`EchoServer`** | `Server`, `_EchoServer()` | Derived `core.Server` `BeamAttribute` scoped to Rays Echo servers (analogous to `FiberServer`). Registers `"EchoServer"` = `"<name>"` (default `"primary"`) for Echo-local grouping and parent `"Server"` = `"rays.echo.<name>"` so framework-agnostic modules like `rays-web-security` isolate Echo servers from `rays-fiber` servers. |
| **`EchoController`** | `Controller`, `_EchoController()` | Stereotype marker for Echo controllers. Because it embeds `Controller`, structs embedding either `Controller` (when only `rays-echo` is imported) or `EchoController` (required when coexisting with `rays-fiber`) match `EchoControllerBeamProvider`. Supports `EchoServer`, `RequestMapping`, DI, and embedded middlewares. |
| **`EchoPathFilter`** | `Component`, `_EchoPathFilter()` | Stereotype marker for path/global middleware filters registered on `*echo.Echo` before controllers and `HttpSecurity`. Supports `EchoServer` and optional `RequestMapping` (`Path` / `Method`). |
| **`EchoAppProvider`** | `Provide(controllerType reflect.Type) (*echo.Echo, Error)`<br>`Shutdown() Error` | Manages `*echo.Echo` instances per configured server name. `Provide` inspects `controllerType` (e.g., `reflect.TypeFor[*MyController]()`) for an `EchoServer` (or legacy `core.Server`) annotation via `DefaultTypeCache`, returning the configured `*echo.Echo` (or `"primary"` when unannotated / `nil`) and returning an `InvalidServerName` `Error` if undefined. |
| **`EchoConfig`** | `EchoConfig(*echo.Config)` | Customizer interface for `*echo.Config` passed to `echo.NewWithConfig(...)` (`Renderer`, `Validator`, `HTTPErrorHandler`, `Router`, `Binder`, `Logger`, etc.). Supports `EchoServer` grouping. |
| **`EchoErrorHandler`** | `ErrorHandler() echo.HTTPErrorHandler` | Optional interface an `EchoController` may implement to provide a custom `echo.HTTPErrorHandler` scoped to the routes (and middlewares) registered by that controller. Takes precedence over global `EchoConfig` `HTTPErrorHandler` and `echo.DefaultHTTPErrorHandler(false)`. |
| **`EchoStartConfig`** | `EchoStartConfig(*echo.StartConfig)` | Customizer interface for Echo v5's `echo.StartConfig` (address, graceful timeout, TLS, `BeforeServeFunc`, `ListenerNetwork`, banner/port flags). Supports `EchoServer` grouping and `rays-web-security/pkg/certs` `ServerTLSProvider` / `ServerTLSCustomizer`. |
| **`EchoTemplateFS`** | `TemplateFS() fs.FS` | Optional interface a `Component` may implement (with optional `EchoServer` annotation) to supply an `fs.FS` (such as `embed.FS` or `os.DirFS`) for the auto-configured HTML template engine. |
| **`EchoHandler`** | `Handler() echo.MiddlewareFunc` | Middleware interface (analogous to `FiberHandler`) for native Echo v5 middlewares embedded in `EchoController`, `EchoPathFilter`, or controller method annotation structs. |
| **`EchoPreTxHandler`** | `EchoHandler`, `PreTxBinding()` | Optional marker interface (analogous to `FiberPreTxHandler`) for context-enriching middlewares (e.g., `Otel`) that must run *before* `TransactionManager.SetContext`. |
| **`EchoPreHandler`** | `EchoHandler`, `PreRouting()` | Optional marker interface for Echo `Pre` middlewares (`Rewrite`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) that must be registered with `app.Pre(...)` (before routing) when embedded in a global `EchoPathFilter`. |
| **`EchoFilterHandler`** | `Filter(http.Handler) http.Handler` | Middleware interface (analogous to `FiberFilterHandler`) for standard `net/http` middlewares wrapped via `echo.WrapMiddleware(filter.Filter)`. Supported on `EchoPathFilter`, `EchoController`, and method annotation structs. |
| **`SessionStoreEngine`** | `Store(instance string) sessions.Store` | Interface implemented by session store drivers (analogous to `StorageEngine`). The driver name comes from its `Qualifier`. |
| **`SessionStoreProvider`** | `Provide(name string) sessions.Store` | Service interface (analogous to `StorageProvider`) resolving `"default"`, `"<driver>"`, or `"<driver>:<instance>"` (e.g., `"memory:primary"`, `"cookie:primary"`, `"filesystem:primary"`). |

---

## 4. Multi-Framework Coexistence, Server Lifecycle & Controllers (`internal/autoconfig/` & `internal/controllers/`)

### 4.1 Derived `EchoServer` Attribute & Multi-Framework Isolation (`server_attribute.go`, `autoconfig.go`)
To allow `rays-echo` and `rays-fiber` to be imported and even run simultaneously in the same Rays application without colliding on `Server` names, `HttpSecurity` chains, or default server ports:

- **`EchoServerPrefix = "rays.echo"`** (`internal/controllers/utils.go`).
- **`EchoServerEvaluator`** (`internal/controllers/server_attribute.go`) implements `rays v0.6.0-rc.1`'s **`DerivedBeamAttributeEvaluator`**:
  - `EvaluateBeamAttribute(beam Beam) (string, Error)`: parses `EchoServer` via `DefaultTypeCache.ParseForInterface[EchoServer](beam.AnnotatedType())`, returning `"Name"` (defaulting to `"primary"`).
  - `EvaluateParentBeamAttribute(beam Beam) (string, Error)`: returns `EchoServerPrefix + "." + beam.Attributes()["EchoServer"]` (e.g., `"rays.echo.primary"`, `"rays.echo.api"`), isolating Echo `HttpSecurity` Beams from `"rays.fiber.<name>"` under the shared parent `"Server"` attribute.
  - Because Rays validates derived attribute hierarchies in `BeamBuilder.Build()`, embedding conflicting attributes (such as `Server` + `EchoServer`, or `FiberServer` + `EchoServer` on the same Beam) automatically fails fast with an `Error`.
- **Conditional `SecurityEngine` Registration (`internal/autoconfig/autoconfig.go`)**:
  - `EchoAutoConfiguration.SecurityEngine` injects:
    - `httpSecurity map[string][]*HttpSecurity` `@:"Inject{GroupBy=EchoServer}"`
    - `controllers []*controllers.EchoControllerConfig` `@:"Inject"`
    - `filters []EchoPathFilter` `@:"Inject"`
  - Returns `DefaultSecurityEngine{}.New(controllers.EchoServerPrefix)` **only** when `len(that.controllers) > 0 || controllers.HasMappedPathFilter(that.filters) || len(that.httpSecurity) > 0`; otherwise returns `nil` (so Rays unregisters the Beam and an inactive/profile-disabled Echo stack does not advertise itself to `rays-web-security`).
- **Lazy / On-Demand Server Initialization**:
  - `DefaultAppProvider.PostConstruct()` only eagerly creates Echo servers for server names that have a path-mapped `EchoPathFilter` (`HasMappedPathFilter`) or an `EchoServer`-annotated `*HttpSecurity`.
  - Controllers lazily initialize their target server when `EchoControllerConfig.PostConstruct()` calls `provider.Provide(this.parent.Type())`.
  - Consequently, importing `rays-echo` alongside `rays-fiber` when Echo controllers are disabled (e.g., via `ConditionalOnProfile`) starts **no** Echo servers and binds **no** ports (`provider.HasApp("primary") == false`).
- **Single-Framework Ergonomics Preserved**:
  - When only `rays-echo` is active in an application, unannotated `Controller` and unannotated `*HttpSecurity` Beams still work automatically (`rays-web-security` binds unannotated `"primary"` to the sole registered `"rays.echo"` engine, and warns+merges legacy bare `Server` annotations into `"rays.echo.<name>"`).
  - When both `rays-echo` and `rays-fiber` are active simultaneously, controllers embed `EchoController`/`FiberController` and `*HttpSecurity` Beams declare `EchoServer`/`FiberServer`.

### 4.2 Configuration, Multi-Server Support & Error Handler Dispatch (`app_config.go` & `internal/autoconfig/config/echo.yaml`)
- `EchoServersConfigurationProperties` bound to `ConfigurationProperties` `Name:"rays.echo"`:
  ```yaml
  rays:
    echo:
      servers:
        primary:
          address: ":1323"
          config:
            formParseMaxMemory: 33554432 # 32MB
            enablePathUnescapingStaticFiles: false
            noGroupAutoRegister404Routes: false
          start:
            listenerNetwork: "tcp4"
            gracefulTimeout: 10s
            hideBanner: false
            hidePort: false
          template:
            enabled: false
            directory: ""
            extension: ".html"
            layouts: []
            leftDelim: "{{"
            rightDelim: "}}"
            reload: false
            contextKeys: ["Csrf"]
  ```
- `EchoAppServerConfig` injects all Echo-specific customizers grouped by **`GroupBy=EchoServer,Default=primary`**:
  - `*EchoServersConfigurationProperties`
  - `configCustomizer map[string][]EchoConfig` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `startCustomizer map[string][]EchoStartConfig` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `validators map[string][]echo.Validator` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `renderers map[string][]echo.Renderer` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `templateFS map[string][]EchoTemplateFS` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `templateConfigs map[string][]html.TemplateConfig` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `funcMappers []web.FuncMapper` `@:"Inject"`
- **Auto-Wiring Order in `Config(name string)`**:
  1. Build base `echo.Config` from YAML (`formParseMaxMemory`, `enablePathUnescapingStaticFiles`, `noGroupAutoRegister404Routes`).
  2. Auto-wire `config.Validator` (see Section 5.1) and `config.Renderer` (see Section 5.2).
  3. Invoke all `EchoConfig` customizers for `name` (allowing explicit overrides of `Validator`, `Renderer`, `HTTPErrorHandler`, etc.).
  4. **Controller-Level Error Handler Dispatch**:
     - Capture `fallback := config.HTTPErrorHandler` (defaulting to `echo.DefaultHTTPErrorHandler(false)` if `nil`).
     - Wrap `config.HTTPErrorHandler` so that on any request error it checks `c.Get(errorHandlerContextKey)` (internal reserved key `"_rays_echo_error_handler"`) for a controller-scoped `echo.HTTPErrorHandler`:
       1. **Controller `EchoErrorHandler`**: If present and non-nil, invokes it.
       2. **Server `EchoConfig`**: Otherwise invokes the server's configured `config.HTTPErrorHandler`.
       3. **Echo v5 Default**: Otherwise invokes `echo.DefaultHTTPErrorHandler(false)`.
     - Unmatched routes (e.g., `404 Not Found`), controllers not implementing `EchoErrorHandler`, and controllers whose `ErrorHandler()` returns `nil` automatically fall back to steps 2 and 3.
- When building `echo.StartConfig`, checks customizers for `certs.ServerTLSProvider` and `certs.ServerTLSCustomizer` to populate `startConfig.TLSConfig` (matching `rays-fiber/internal/controllers/app_config.go`).

### 4.3 `DefaultAppProvider` (`app_provider.go`)
- Implements `EchoAppProvider`, `BeamRunner` (`Run(wg *sync.WaitGroup)`), `BeamShutdown` (`Shutdown() Error`), `BeamPostConstruct`, plus `HasApp(name string) bool`.
- Injects:
  - `filters map[string][]EchoPathFilter` `@:"Inject{GroupBy=EchoServer,Default=primary}"`
  - `echoHttpSecurity map[string][]*HttpSecurity` `@:"Inject{GroupBy=EchoServer}"`
  - `securityMiddlewares Foundry[*EchoSecurityAppHandler]` `@:"Inject"`
  - `securityFilterChain Optional[SecurityFilterChain]` `@:"Inject"`
  - `txManager Optional[TransactionManager]` `@:"Inject"`
- **Type-Based `Provide(controllerType reflect.Type) (*echo.Echo, Error)`**:
  - Uses `DefaultTypeCache.ParseForInterface[Server](controllerType)` (which matches both `EchoServer` and legacy `core.Server`) to resolve `"Name"`, defaulting to `"primary"`.
  - Delegates to internal `provide(name string) (*echo.Echo, Error)` which returns `InvalidServerName` if undefined and propagates any `customize` error (including `SecurityFilterChain.Initialize` errors).
- **Echo v5 Server Start & Graceful Shutdown**:
  - Uses `echo.StartConfig.Start(ctx, app)` with a cancellable `context.Context` inside `wg.Go(...)`, and invokes `cancel()` in `Shutdown()`.
- **`EchoPathFilter` Registration**:
  - Collects embedded `EchoHandler` and `EchoFilterHandler` (wrapped via `echo.WrapMiddleware`) fields on each `EchoPathFilter` in field declaration order.
  - **Security Filter Filtering**: Checks `hasSecurity := hasChain && chain.HasHttpSecurity(EchoServerPrefix + "." + name)`. When `hasSecurity` is true, skips any embedded middleware whose type embeds `SecurityEventFilter` (covering both `PreAuthenticationFilter` and `PostAuthorisationFilter`), preventing double-registration of `Session`/`Csrf` and skipping standalone auth middlewares like `BasicAuth`/`KeyAuth`.
  - **Pre-Routing & Path/Method Scoping in Echo v5**:
    - Middlewares implementing `EchoPreHandler` on a global `EchoPathFilter` (no `RequestMapping` `Path`) register via `app.Pre(...)` so URL/method rewriting executes before Echo's router runs.
    - Regular middlewares without `RequestMapping` `Path` register directly via `app.Use(...)`.
    - When `RequestMapping` has `Path` (and optional `Method`): wraps the filter's middleware chain in a lightweight guard registered on `app.Use(...)` that checks `c.Request().URL.Path` (segment-boundary prefix match when no `Method`, or path + `c.Request().Method` match when `Method` is set and not `ALL`) and calls `next(c)` directly when unmatched.
- **`TransactionManager` Context Binding & `SecurityFilterChain` Initialization**:
  - If `hasSecurity`:
    1. Registers `bindTxContextHandler(txMgr)` (if `Optional[TransactionManager]` is present) on `app.Use(...)`, binding `c.Request().Context()` to `txMgr.SetContext(...)` and restoring the previous context on `defer`.
    2. Forges `*EchoSecurityAppHandler` via `Foundry[*EchoSecurityAppHandler]` with `PrototypeContextProxyType = app` and `PrototypeContextProxyInstance = name`, and calls `chain.Initialize(securityServerName, mdw)`, propagating any returned `Error`.

### 4.4 `EchoControllerBeamProvider` & `EchoControllerConfig` (`beam_provider.go`, `controller.go`)
- `EchoControllerBeamProvider` embeds `EchoController` and implements `rays v0.6.0-rc.1`'s updated `BeamProvider` signature:
  ```go
  ProvideBeam(instance reflect.Type, container InitializingContext) (parent Beam, controller []Beam, err Error)
  ```
  using `RaiseVal(parentBuilder.Build())` and returning any builder error cleanly.
- `EchoControllerConfig.PostConstruct()`:
  1. Resolves target `*echo.Echo` via `this.provider.Provide(this.parent.Type())`.
  2. Checks if `instance` implements `EchoErrorHandler`; if `errHandler := eh.ErrorHandler()` is non-nil, prepares a controller error-handler middleware setting `c.Set(errorHandlerContextKey, errHandler)`.
  3. Discovers valid controller methods via `ControllerMethod.FromMethod` (skipping `<autogenerated>` methods).
  4. **Methodless Controller Scoping** (mirroring `rays-fiber`'s `scopeErrorHandler`):
     - If a controller has a `RequestMapping` `Path` and zero endpoint methods, registers its middlewares via a path-prefix guard on `app.Use(...)` only if it has at least one middleware (so an empty methodless controller does not hijack `ErrNotFound`).
     - If `errHandler != nil`, uses scoped `enter`/`leave`/middleware wrapping tracking scope ownership, downstream error records (identity + wrapped error chain matching), and panic restoration so own-middleware errors (pre and post `next`) use the controller's `EchoErrorHandler` while downstream routes, unmatched `404`s, and later controllers with their own `EchoErrorHandler` are never hijacked.
  5. Collects controller-level and method-level middlewares (`EchoHandler` + `EchoFilterHandler` via `echo.WrapMiddleware`), preserving field declaration order, separating `EchoPreTxHandler` into `preTxMiddlewares` vs `postTxMiddlewares`, and deduplicating controller middlewares overridden on a method.
  6. When `hasSecurity` is active for that server, also skips any `SecurityEventFilter`-marked middleware on the controller or method.
  7. Uses an internal `echoRouter` interface satisfied by both `*echo.Echo` and `*echo.Group` (`app.Group(path)` when controller has a `RequestMapping` `Path`).
  8. Attaches middleware chain per route in deterministic order:
     `ctrlErrorHandler` (if present) → `preTxMiddlewares` → `bindTxContextHandler(txMgr)` (if `TransactionManager` present) → `postTxMiddlewares` → route handler.
  9. Registers routes via `router.Any(routePath, handler, middlewares...)` (for `ALL`) or `router.Add(routeMethod.String(), routePath, handler, middlewares...)` (for `GET`, `HEAD`, `POST`, `PUT`, `PATCH`, `DELETE`, `CONNECT`, `OPTIONS`, `TRACE`, `QUERY`).

### 4.5 Optimized Controller Method Signatures & Factory Methods (`controller_method.go`)
Mirroring `rays-fiber`'s `#39`/`#40` dispatch optimization, supporting both direct handlers (zero-reflection fast path when no annotation struct is present; stack-allocated `[3]`/`[4]reflect.Value` arrays when annotated) and annotated factory methods (returning a handler function once at startup for zero per-request reflection overhead):

| Variant | Method Signature (after optional anonymous struct) | Notes |
| :--- | :--- | :--- |
| `CANONICAL` | `func(*echo.Context) error` | Native `echo.HandlerFunc` (fast path when unannotated) |
| `CANONICAL_VOID` | `func(*echo.Context)` | Wrapped to return `nil` |
| `HTTP_HANDLER_FUNC` | `func() http.HandlerFunc` | Called once at registration, wrapped with `echo.WrapHandler` |
| `HTTP_HANDLER` | `func() http.Handler` | Called once at registration, wrapped with `echo.WrapHandler` |
| `HTTP_FUNC` | `func(http.ResponseWriter, *http.Request)` | Wrapped with `echo.WrapHandler(http.HandlerFunc(...))` |
| `CANONICAL_FACTORY` | `func(_ struct{...}) echo.HandlerFunc` | Annotated factory called once at startup (zero reflection per request) |
| `CANONICAL_VOID_FACTORY` | `func(_ struct{...}) func(*echo.Context)` | Annotated factory called once at startup |
| `HTTP_FUNC_FACTORY` | `func(_ struct{...}) func(http.ResponseWriter, *http.Request)` | Annotated factory called once at startup |

---

## 5. Validation (`rays/pkg/i18n`) & Template Configuration (`pkg/template/html`)

### 5.1 Automatic Validator Registration (`internal/controllers/validator.go` & `app_config.go`)
Because `rays/pkg/i18n.MessageSourceValidator` defines `Validate(data any) error`, it natively satisfies Echo v5's `echo.Validator` interface (`Validate(i any) error`).

- **Default Fallback Validator (`DefaultValidatorAutoConfig`)**:
  - A `Configuration` Beam in `internal/controllers/validator.go` provides a default `echo.Validator` wrapping `validator.New()` (from `github.com/go-playground/validator/v10`) guarded by `ConditionalOnMissingBeam`.
  - When an application registers a `rays/pkg/i18n.MessageSourceValidator` Beam (e.g., `DefaultMessageSourceValidator`) OR any custom `echo.Validator` Beam, `ConditionalOnMissingBeam` detects the existing `echo.Validator`-assignable Beam and automatically steps aside.
- **Per-Server & Global Resolution in `EchoAppServerConfig.Config(name)`**:
  1. Resolves from `validators[name]` (`map[string][]echo.Validator`, grouped by `EchoServer`, default `"primary"`).
  2. For secondary servers without a server-specific validator, falls back to `validators["primary"]` so a single unannotated `MessageSourceValidator` Beam works across all servers without DI ambiguity.
  3. Any `EchoConfig` customizer running afterward can still inspect or override `config.Validator`.
- **Integration with `rays-web-security`, `rays v0.6.0-rc.1` `i18n` & Controllers**:
  - `EchoSecurityHandler.BindBody(obj)` calls `c.Bind(obj)` followed by `c.Validate(obj)` whenever `c.Echo().Validator != nil`, so `FormLoginFilter` validation and localized `TranslateValidationErrors` work out of the box when a `MessageSourceValidator` Beam is registered.
  - Controllers can call `c.Validate(dto)` directly and inject `i18n.MessageSourceValidator` to translate errors for the active locale (`i18n.LocaleContextHolder`).
  - Uses `rays v0.6.0-rc.1`'s updated `LocaleMessageBundle` error-returning registration APIs in tests and documentation.

### 5.2 HTML Template Engine & Configuration (`pkg/template/html/` & `app_config.go`)
- **Idiomatic Go `html/template` Engine (`pkg/template/html/html.go`)**:
  - Echo v5-native port of `rays-fiber/pkg/template/html` with zero Fiber dependencies, using Go stdlib `html/template` and `io/fs`.
  - Implements **`echo.Renderer`**: `Render(c *echo.Context, w io.Writer, name string, data any) error`.
  - Constructors:
    - `html.New(directory, extension string) *Engine` — scans a local directory.
    - `html.NewFS(fsys fs.FS, extension string) *Engine` — scans any `fs.FS` (e.g., `embed.FS` directly, without needing `http.FS`).
  - Supports standard Go `{{block}}` / `{{define}}` / `{{template}}` layouts, multi-level nested layouts, partials, built-in `include` and `toHTML` template functions, thread-safe per-`(view, layouts)` template caching (`sync.RWMutex`), custom delimiters (`Delims(left, right)`), hot reloading (`Reload(bool)`), `AddFunc` / `AddFuncMap`, default layouts (`SetDefaultLayouts(layouts ...string)`), and `SetContextKeys(keys ...string)` (cloning map data and propagating configured `*echo.Context` values such as `"Csrf"`, `"Lang"`, etc. into view data without mutating the caller's map).
  - Exports **`TemplateConfig`** interface (`TemplateConfig(engine *Engine)`) so components (optionally annotated with `EchoServer`) can further customize the auto-configured `*html.Engine`.
- **Automatic Renderer Wiring in `EchoAppServerConfig.Config(name)`** (highest to lowest precedence):
  1. Explicit `config.Renderer` set inside a user's `EchoConfig` customizer.
  2. A user-registered `echo.Renderer` Beam (from `renderers[name]`, falling back to `renderers["primary"]` if none for `name`) — supports `echo.TemplateRenderer` or any third-party renderer (`templ`, `pongo2`, etc.).
  3. Auto-configured `*html.Engine` when `rays.echo.servers.<server>.template.enabled: true` OR when an `EchoTemplateFS` Beam is registered for that server:
     - Uses `EchoTemplateFS.TemplateFS()` if provided, else `template.directory` from YAML.
     - Automatically discovers **all** registered `rays/pkg/web.FuncMapper` Beams (via `fnMaps []web.FuncMapper` `@:"Inject"` — automatically picking up `rays/pkg/web.LocaleFuncMap` for `translate`/`cardinal`/`ordinal`/`ranges`, Sprig, and user function maps), merges them via `web.TemplateFunctionMap{}.New()`, and calls `engine.AddFuncMap(...)`.
     - Applies YAML settings (`extension`, `layouts`, `leftDelim`, `rightDelim`, `reload`, `contextKeys`) and invokes any `html.TemplateConfig` customizers for that server.
  4. Otherwise `config.Renderer` remains `nil` (Echo v5 default).

---

## 6. Session Store Drivers (`pkg/sessions/`)

Modeled directly after `rays-fiber/pkg/storage`, scoped specifically to `github.com/gorilla/sessions.Store` implementations. Both built-in drivers live inside the root `rays-echo` module (no separate `go.mod` files).

### 6.1 Provider Service (`pkg/sessions/internal/provider.go` & `pkg/sessions/sessions.go`)
- `pkg/sessions/sessions.go` blank-imports `pkg/sessions/internal`, `pkg/sessions/drivers/memory`, and `pkg/sessions/drivers/gorilla`.
- `SessionStoreProviderService` (`Service`, implements `SessionStoreProvider`):
  - Injects `primary sessions.Store` (`@:"Inject"`) and `providers map[string]SessionStoreEngine` (`@:"Inject"`).
  - Caches instantiated stores by `(Provider, Instance)`.
  - `Provide(name string) sessions.Store`:
    - `""` or `"default"` → returns `this.primary`.
    - `"<driver>"` → resolves `"<driver>:primary"`.
    - `"<driver>:<instance>"` → returns cached store or creates one via `providers[driver].Store(instance)`, falling back to `this.primary` if the driver is unknown.

### 6.2 In-Memory Driver (`pkg/sessions/drivers/memory`)
- **`MemoryStore`** (implements `gorilla/sessions.Store`): a trimmed-down, in-memory equivalent of `sessions.CookieStore` **without encryption or signing keys**.
  - Concurrency-safe (`sync.RWMutex`) in-memory map of `sessionID -> {values map[any]any, expiresAt time.Time}`.
  - `Options *sessions.Options` + `MaxAge(age int)` helper.
  - `Get(r, name)`: delegates to `sessions.GetRegistry(r).Get(s, name)` (same per-request caching as `CookieStore`).
  - `New(r, name)`: creates `sessions.NewSession(s, name)` with copied `*s.Options` and `IsNew = true`. If cookie `name` exists and matches a non-expired entry in memory, sets `session.ID`, clones stored `Values`, and sets `IsNew = false`. Never returns a `nil` session.
  - `Save(r, w, session)`:
    - If `session.Options.MaxAge < 0`: deletes `session.ID` from memory and writes an expired deletion cookie via `sessions.NewCookie(session.Name(), "", session.Options)`.
    - Otherwise (`MaxAge >= 0`, supporting both timed cookies and `MaxAge == 0` browser-session cookies): generates a cryptographically random 32-byte `session.ID` (base64 RawURLEncoding) if `session.ID == ""`, stores a cloned map of `session.Values` (with `expiresAt` when `MaxAge > 0`), sets `IsNew = false`, and writes the cookie via `http.SetCookie(w, sessions.NewCookie(session.Name(), session.ID, session.Options))`.
  - `Delete(id string)`: removes a session ID from memory (used by `SessionRefresh()` to invalidate old IDs against session fixation).
  - Lazy expiry check on lookup + periodic/optional GC (`gcInterval`) with `Close()` / `Shutdown()` cleanup.
- **Auto-config (`pkg/sessions/drivers/memory/internal/memory.go`)**:
  - `MemoryConfigurationProperties` (`Name:"rays.echo.sessions"`, field `memory map[string]memoryConfig`).
  - `MemoryAutoConfig` registers `SessionStoreEngine` with `Qualifier` `Name:"memory"` and a default `sessions.Store` guarded by `ConditionalOnProperty` `Name:"rays.echo.sessions.primary" HavingValue:"memory"`.
  - Supports `MemoryConfigOverride` (`MemoryConfigOverride(instance string, config *MemoryConfig)`).

### 6.3 Gorilla Built-In Drivers (`pkg/sessions/drivers/gorilla`)
- **`cookie` driver** (`sessions.NewCookieStore`):
  - `CookieConfigurationProperties` (`Name:"rays.echo.sessions"`, field `cookie map[string]cookieConfig` with `keyPairs []string` and cookie `Options` fields).
  - `CookieAutoConfig` registers `SessionStoreEngine` with `Qualifier` `Name:"cookie"` and default `sessions.Store` guarded by `ConditionalOnProperty` `Name:"rays.echo.sessions.primary" HavingValue:"cookie"`.
  - Supports `CookieStoreConfigOverride(instance string, config *CookieStoreConfig)`.
- **`filesystem` driver** (`sessions.NewFilesystemStore`):
  - `FilesystemConfigurationProperties` (`Name:"rays.echo.sessions"`, field `filesystem map[string]filesystemConfig` with `path string`, `maxLength int`, `keyPairs []string`, and cookie `Options` fields).
  - `FilesystemAutoConfig` registers `SessionStoreEngine` with `Qualifier` `Name:"filesystem"` and default `sessions.Store` guarded by `ConditionalOnProperty` `Name:"rays.echo.sessions.primary" HavingValue:"filesystem"`.
  - Supports `FilesystemStoreConfigOverride(instance string, config *FilesystemStoreConfig)`.

### 6.4 Default Session Drivers YAML (`internal/autoconfig/config/echoSessions.yaml`)
```yaml
rays:
  echo:
    sessions:
      primary: memory # memory | cookie | filesystem (or future third-party drivers)
      memory:
        primary:
          gcInterval: 10s
          path: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
      cookie:
        primary:
          keyPairs: []
          path: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
      filesystem:
        primary:
          path: ""
          maxLength: 4096
          keyPairs: []
          cookiePath: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
```

---

## 7. Middlewares (`pkg/middleware/` & `pkg/middleware/extras/otel/`)

### 7.1 Shared Infrastructure & Middleware Conventions
- `pkg/middleware/internal/config.go`: `EchoMwConfig[T]` (`ConfigurationProperties` `Name:"rays.echo"`), resolving `Server` / `EchoServer` attribute via `DefaultTypeCache.ParseForInterface[Server](reflect.TypeOf(instance))` with `"primary"` fallback (accessible to both `pkg/middleware` and `pkg/middleware/extras/otel`).
- `pkg/middleware/samesite.go`: Parses YAML string values (`"Default"`, `"Lax"`, `"Strict"`, `"None"`) into `http.SameSite`.
- **Mandatory Docstrings, Default YAML Documentation & Customizer Interfaces (Every Middleware)**:
  - **All types** (middleware structs, config structs, customizer interfaces, helper types) MUST have full Go doc comments mirroring `rays-fiber/pkg/middleware/cors.go`.
  - Each middleware struct docstring MUST include:
    1. `# Example` showing embedding inside `EchoController` / `EchoPathFilter` and implementing `<Name>Config`.
    2. `# Configuration` listing all supported customizer interfaces and linking to upstream Echo v5 middleware docs.
    3. `# Properties mapping :` documenting the exact default `ConfigurationProperties` YAML block from `internal/autoconfig/config/echoMiddleware.yaml`.
  - Each middleware MUST define dedicated interfaces on the parent `EchoController` / `EchoPathFilter` for **every non-YAML-configurable property** (callbacks, functions, interfaces, custom stores/balancers/extractors/error handlers/before funcs/skippers) **plus** a `<Name>Config(config *middleware.<Name>Config)` interface to review/modify the resolved Echo config struct directly.

### 7.2 Security-Integrated Middlewares
1. **`Session`** (`pkg/middleware/session.go`) — embeds **`PostAuthorisationFilter`**:
   - Injects `SessionStoreProvider` and `*EchoMwConfig[sessionConfig]`.
   - YAML (`rays.echo.servers.primary.session`): `store: null` (defaults to `"default"` → `rays.echo.sessions.primary`), `cookieName: "sessionid"`, plus optional cookie option overrides (`cookieDomain`, `cookiePath`, `cookieSameSite`, `cookieMaxAge`, `cookieSecure`, `cookieHTTPOnly`, `cookiePartitioned`).
   - Customization interfaces: `SessionSkipper`, `SessionStoreOverride` (`SessionStore() sessions.Store`), `SessionConfig`, `SessionSecurityConfig`.
   - Context helpers: `SessionFromContext(c *echo.Context) (*sessions.Session, error)` and `GetSession(name string, c *echo.Context) (*sessions.Session, error)`.
   - Registers Echo v5's `Response.Before(...)` hook (via `echo.UnwrapResponse`) when session mutations occur via `EchoSecurityHandler` (dirty-tracked) so `sessions.Save` runs **once** immediately before headers/status are committed.
2. **`Csrf`** (`pkg/middleware/csrf.go`) — embeds **`PostAuthorisationFilter`**:
   - Wraps Echo v5 `middleware.CSRFConfig`.
   - YAML (`rays.echo.servers.primary.csrf`): `tokenLength: 32`, `tokenLookup: "header:X-CSRF-Token"`, `contextKey: "csrf"`, `cookieName: "_csrf"`, `cookieDomain`, `cookiePath`, `cookieMaxAge: 86400`, `cookieSecure`, `cookieHTTPOnly`, `cookieSameSite: "Lax"`, `trustedOrigins: []`.
   - Customization interfaces: `CsrfSkipper`, `CsrfAllowSecFetchSite`, `CsrfGenerator`, `CsrfErrorHandler`, `CsrfConfig`, `CsrfSecurityConfig`.
3. **`BasicAuth`** (`pkg/middleware/basic_auth.go`) — embeds **`PreAuthenticationFilter`**:
   - Wraps Echo v5 `middleware.BasicAuthConfig`. Supports YAML `realm`, `allowedCheckLimit`, and `users` map (using `crypto/subtle.ConstantTimeCompare`).
   - Customization interfaces: `BasicAuthSkipper`, `BasicAuthValidator`, `BasicAuthConfig`.
4. **`KeyAuth`** (`pkg/middleware/key_auth.go`) — embeds **`PreAuthenticationFilter`**:
   - Wraps Echo v5 `middleware.KeyAuthConfig`. Supports YAML `keyLookup`, `authScheme`.
   - Customization interfaces: `KeyAuthSkipper`, `KeyAuthValidator`, `KeyAuthErrorHandler`, `KeyAuthConfig`.

### 7.3 Built-In Echo v5 Middlewares (`pkg/middleware/`)
Each implements `EchoMwConfig[T]`, `InnerBeamPostConstruct`, `EchoHandler`, full docstrings with default YAML mapping, per-callback interfaces for unconfigurable properties, and a `*Config` review interface:

- **`RequestLogger`** (`middleware.RequestLoggerConfig` — `RequestLoggerSkipper`, `RequestLoggerBeforeNextFunc`, `RequestLoggerLogValuesFunc`, `RequestLoggerConfig`)
- **`Recover`** (`middleware.RecoverConfig` — `RecoverSkipper`, `RecoverLogErrorFunc`, `RecoverConfig`)
- **`CORS`** (`middleware.CORSConfig` — `CorsSkipper`, `CorsAllowOriginFunc`, `CorsConfig`)
- **`RequestID`** (`middleware.RequestIDConfig` — `RequestIDSkipper`, `RequestIDGenerator`, `RequestIDHandler`, `RequestIDConfig`)
- **`Secure`** (`middleware.SecureConfig` — `SecureSkipper`, `SecureConfig`)
- **`ContextTimeout`** (`middleware.ContextTimeoutConfig`, optional `Duration` struct tag — `ContextTimeoutSkipper`, `ContextTimeoutErrorHandler`, `ContextTimeoutConfig`)
- **`Gzip`** (`middleware.GzipConfig` — `GzipSkipper`, `GzipConfig`)
- **`Decompress`** (`middleware.DecompressConfig` — `DecompressSkipper`, `DecompressDecompressor`, `DecompressConfig`)
- **`BodyLimit`** (`middleware.BodyLimitConfig` — `BodyLimitSkipper`, `BodyLimitConfig`)
- **`BodyDump`** (`middleware.BodyDumpConfig` — `BodyDumpSkipper`, `BodyDumpHandler`, `BodyDumpConfig`)
- **`RateLimiter`** (`middleware.RateLimiterConfig` + default `RateLimiterMemoryStoreConfig` — `RateLimiterSkipper`, `RateLimiterBeforeFunc`, `RateLimiterIdentifierExtractor`, `RateLimiterStore`, `RateLimiterErrorHandler`, `RateLimiterDenyHandler`, `RateLimiterConfig`)
- **`Static`** (`middleware.StaticConfig` — `StaticSkipper`, `StaticFilesystem`, `StaticConfig`)
- **`Rewrite`** (`middleware.RewriteConfig`, implements `EchoPreHandler` — `RewriteSkipper`, `RewriteConfig`)
- **`Redirect`** (`middleware.RedirectConfig` with configurable mode `HTTPS`, `HTTPSWWW`, `HTTPSNonWWW`, `WWW`, `NonWWW`, implements `EchoPreHandler` — `RedirectSkipper`, `RedirectConfig`)
- **`AddTrailingSlash`** / **`RemoveTrailingSlash`** (`middleware.AddTrailingSlashConfig` / `middleware.RemoveTrailingSlashConfig`, implement `EchoPreHandler` — `*Skipper`, `*Config`)
- **`MethodOverride`** (`middleware.MethodOverrideConfig`, implements `EchoPreHandler` — `MethodOverrideSkipper`, `MethodOverrideGetter`, `MethodOverrideConfig`)
- **`Proxy`** (`middleware.ProxyConfig` — `ProxySkipper`, `ProxyBalancer`, `ProxyTransport`, `ProxyModifyResponse`, `ProxyErrorHandler`, `ProxyConfig`)

### 7.4 OpenTelemetry Sub-Module (`pkg/middleware/extras/otel/`)
Modeled after `rays-fiber/pkg/middleware/contrib/otel/otel.go`, wrapping **`github.com/labstack/echo-otel/v5`** (`echootel`):
- **`Otel` struct**:
  - Implements `EchoHandler`, **`EchoPreTxHandler`** (`PreTxBinding()` — runs before `TransactionManager` context binding so the span context flows into `txMgr.GetContext()`), and `InnerBeamPostConstruct`.
  - Injects `*EchoMwConfig[otelConfig]`, `Logging`, `Optional[oteltrace.TracerProvider]`, `Optional[otelmetric.MeterProvider]`, and `Optional[propagation.TextMapPropagator]` (seamless integration with `rays-otel`).
- **YAML config** (`rays.echo.servers.primary.otel` in `internal/autoconfig/config/echoMiddleware.yaml`, documented in `Otel` docstring):
  - `serverName: ""`
  - `capturedContextKeys: ["httpPolicy"]` (attached via `SpanEndAttributes` as `echo.context.<key>`, mirroring `capturedLocals` in `rays-fiber`)
  - `logMissingContextKeys: false`
- **Customization interfaces**:
  - `OtelSkipper`, `OtelTracerProvider`, `OtelMeterProvider`, `OtelPropagators`, `OtelOnNextError`, `OtelOnExtractionError`, `OtelSpanStartOptions`, `OtelSpanStartAttributes`, `OtelSpanEndAttributes`, `OtelMetricAttributes`, `OtelMetricsRecorder`, and `OtelConfig` (`OtelConfig(*echootel.Config)`).

---

## 8. `rays-web-security` Connector (`internal/security/`)

### 8.1 `EchoSecurityRouter` & `EchoSecurityHandler` (`echo_security.go`)
- **`EchoSecurityRouter`** implements `SecurityRouter` (`Group`, `Use`, `Get`, `Post`) over `echoRouter`. `Use` wraps `func(SecurityHandler) error` into `echo.MiddlewareFunc`, passing `next` into `EchoSecurityHandler{}.New(c, next)`.
- **`EchoSecurityHandler`** implements `SecurityHandler` and `TLSConnectionHandler`:
  - `TLSConnectionState()`: returns `c.Request().TLS`.
  - `Cookie(name)` / `SetCookie(cookie)`: delegates directly to `c.Cookie(name)` / `c.SetCookie(cookie)`.
  - `FormValue(name)`: `c.FormValue(name)`.
  - `Header(name)` / `SetHeader(name, val)`: `c.Request().Header.Get(name)` / `c.Response().Header().Set(name, val)`.
  - `Method()`: `c.Request().Method`.
  - `Path()`: **`c.Request().URL.Path`** (actual request path, NOT Echo's `c.Path()` route pattern, so `HttpSecurity` matchers and post-login redirects work accurately).
  - `URL()`: full URL built from `c.Scheme()`, `c.Request().Host`, and `c.Request().URL`.
  - `BindBody(obj)`: calls `c.Bind(obj)` **and** `c.Validate(obj)` (when `c.Echo().Validator != nil`) so `FormLoginFilter`'s `validate:"required"` tags are enforced identically to Fiber.
  - `Redirect(to, code)`: `c.Redirect(code, to)` (Echo uses `(code, url)` order).
  - `RenderView(view, data)`: propagates `c.Get("Csrf")` into `data["Csrf"]` if unset, then calls `c.Render(http.StatusOK, view, data)`.
  - `Error(code, message)`: `echo.NewHTTPError(code, message)`.
  - `Write(p)`: `c.Response().Write(p)`.
  - `Next()`: invokes `next(c)` if non-nil.
  - `SessionValue(key)`, `SetSessionValue(key, obj)`, `SessionRefresh()` (deletes old ID if store supports `Delete`, clears `sess.ID` to regenerate ID while keeping values), `SessionReset()` (clears values, sets `Options.MaxAge = -1`).

### 8.2 `EchoSecurityAppHandler` (`security_handler.go`)
- `Component` + `Prototype`, embeds `*EchoSecurityRouter`, `Session`, and `Csrf` (with `Session` before `Csrf`).
- Implements `SecurityAppHandler`, `SessionConfig`, `SessionSkipper`, `CsrfConfig`, `CsrfSkipper`, `CsrfErrorHandler`.
- `WithContext(ctx)`: extracts `*echo.Echo` (`PrototypeContextProxyType`) and server name (`PrototypeContextProxyInstance`), validates `securityContextHolder` is present.
- `EnableSession(skipper)`: stores `sessionSkipper` and registers `this.Session.Handler()` via `this.app.Use(...)`.
- `EnableCsrf(skipper)`: stores `csrfSkipper`, registers `this.Csrf.Handler()`, and adds a middleware copying `c.Get(csrfContextKey)` to `c.Set("Csrf", token)` when not skipped.
- `CsrfConfig(cfg)`: sets default `cfg.TokenLookup = "form:_csrf,header:X-Csrf-Token"`, then invokes `Optional[CsrfSecurityConfig]`.
- `SessionConfig(cfg)`: invokes `Optional[SessionSecurityConfig]` and captures `sessionCookieName = cfg.CookieName`.
- `HasSession(handler)`: returns `true` iff cookie `this.sessionCookieName` is present and non-empty on the request.
- `PostAuthorizationFilter(handler)`: sets `c.Set("httpPolicy", securityContextHolder.GetContext().GetHTTPPolicyDebugValue())`.

---

## 9. Documentation (`AGENTS.md`, `docs/` Hugo Site, `README.md` & Code Docstrings)

Modeled directly after `rays/AGENTS.md`, `rays-fiber/docs`, and `rays-fiber/README.md`:

- **`AGENTS.md`** (root guide for AI agents & contributors, modeled after `rays/AGENTS.md`):
  - **General Conventions**: Dot imports, dead-code stripping prevention (`var _, _ = any(&MyController{}).(Stereotype)` / `stereotyper`), private field injection, `internal/autoconfig/config` YAML rules.
  - **Framework Architecture & Bootstrapping**: Blank-importing `_ "github.com/BeamFoundry/rays-echo"`, `EchoServer` derived `BeamAttribute` (`"EchoServer"` / `"rays.echo.<name>"`), conditional `SecurityEngine` & lazy server startup for multi-framework coexistence with `rays-fiber`.
  - **Core APIs**: `EchoController`, `EchoPathFilter`, `RequestMapping`, direct & factory handler signatures, `EchoHandler` / `EchoPreHandler` / `EchoPreTxHandler` / `EchoFilterHandler`, per-controller `EchoErrorHandler` (3-tier fallback & methodless scoping), `EchoAppProvider.Provide(reflect.Type)`, `EchoConfig`, `EchoStartConfig` (+ TLS providers/customizers).
  - **Validation, Templates, Sessions & Middlewares**: Automatic `echo.Validator` / `rays/pkg/i18n.MessageSourceValidator` wiring, `pkg/template/html` + `EchoTemplateFS` + `web.FuncMapper` auto-discovery, `pkg/sessions` (`SessionStoreProvider`, `SessionStoreEngine`, `memory`/`cookie`/`filesystem`), `PreAuthenticationFilter` vs `PostAuthorisationFilter`, built-in Echo v5 middlewares, and `pkg/middleware/extras/otel`.
  - **Testing Conventions**: Ginkgo v2 + Gomega + `rays/pkg/testing` + `rays-echo/pkg/testing`, exact 100% statement coverage enforced by `scripts/check-coverage.awk`.
  - **Development Workflow & `Makefile` Targets**: Complete target reference mirroring `rays/AGENTS.md` Section 7 (toolchain prerequisites, Pre-commit Mutating / Read-Only Quality Gates / Release Preflight / Informative / Workflow tables, `main`/`next` dual-branch workflow, and Recommended Agent Workflow).
- **Code Docstrings**: Every type (exported and key internal types), interface, and exported function/method across the entire repository will have thorough Go docstrings, with middleware docstrings documenting their default `ConfigurationProperties` YAML mapping and customizer interfaces.
- **`README.md`**: Trimmed-down extract of the full documentation (opening with `**This is an extract of the full documentation available at [rays.bfdy.dev](https://rays.bfdy.dev/rays-echo/).**`), mirroring `rays-fiber/README.md` with concise sections for introduction, quickstart, controllers (including `EchoServer`, controller factory methods, per-controller `EchoErrorHandler`, and `EchoAppProvider.Provide`), path filters, multi-framework coexistence with `rays-fiber`, configuration, middlewares, sessions, HTML templates, validation (`rays/pkg/i18n`), and `rays-web-security` integration.
- **`docs/hugo.toml`**:
  - `baseURL = 'https://rays.bfdy.dev/rays-echo/'`
  - `title = 'BeamFoundry Rays Echo'`
  - `theme = 'github.com/alex-shpak/hugo-book'` with `BookSection = 'docs'` and `BookTheme = 'auto'`.
- **`docs/go.mod`**:
  - `module github.com/BeamFoundry/rays-echo/docs` requiring `github.com/alex-shpak/hugo-book v0.15.0` (matching `rays-fiber/docs/go.mod`).
- **`docs/content/`**:
  - `_index.md`: Landing page & table of contents linking to `/rays-echo/docs/...`.
  - `docs/1-introduction.md`: Architecture & core benefits of `rays-echo` with Rays IoC.
  - `docs/2-quickstart.md`: Step-by-step setup (`main.go`, blank imports, first `EchoController`, running with YAML config).
  - `docs/3-controllers/`:
    - `_index.md`: `EchoController`, `RequestMapping`, supported direct & factory handler signatures, multi-server & multi-framework targeting (`EchoServer`), `EchoHandler` / `EchoFilterHandler` (`echo.WrapMiddleware`) / `EchoPreTxHandler`, per-controller **`EchoErrorHandler`** (resolution order, fallback semantics, example), and accessing `*echo.Echo` in tests via **`EchoAppProvider.Provide(reflect.Type)`**.
    - `1-global-filters.md`: `EchoPathFilter`, global vs path/method-scoped filters, `EchoPreHandler` pre-routing filters.
    - `2-security-integration.md`: Integrating `rays-web-security`, `HttpSecurity`, `EchoServer` & multi-framework coexistence with `rays-fiber` (single-framework vs multi-framework rules, profile-gated frameworks, conditional `SecurityEngine`), `PreAuthenticationFilter` / `PostAuthorisationFilter` behavior, `CsrfSecurityConfig`, `SessionSecurityConfig`, TLS/mTLS (`ServerTLSProvider` / `ServerTLSCustomizer`), and `i18n` form validation integration.
  - `docs/4-configuration.md`: `rays.echo.servers.*` YAML reference (including `template` block), `EchoConfig` (including global `HTTPErrorHandler` fallback with `EchoErrorHandler`) & `EchoStartConfig` customizers, multi-server setup with `EchoServer`, and lazy server startup behavior.
  - `docs/5-middlewares/`:
    - `_index.md`: Embedding middlewares, YAML defaults, customizer interfaces, ordering (`EchoPreHandler` / `EchoPreTxHandler`).
    - Individual reference page for every built-in middleware (`addtrailingslash`, `basicauth`, `bodydump`, `bodylimit`, `contexttimeout`, `cors`, `csrf`, `decompress`, `gzip`, `keyauth`, `methodoverride`, `proxy`, `ratelimiter`, `recover`, `redirect`, `removetrailingslash`, `requestid`, `requestlogger`, `rewrite`, `secure`, `session`, `static`), each documenting its default YAML configuration and customizer interfaces.
    - `extras/_index.md` & `extras/1-otel.md`: OpenTelemetry sub-module (`pkg/middleware/extras/otel`), `rays-otel` integration, `PreTxBinding`, `capturedContextKeys` (`httpPolicy`).
  - `docs/6-sessions/`:
    - `_index.md`: `SessionStoreProvider` & `SessionStoreEngine` architecture, `rays.echo.sessions` YAML selection (`"default"`, `"<driver>:<instance>"`), custom third-party driver guide.
    - `1-memory.md`: Default in-memory `MemoryStore` (no encryption keys), GC/TTL, `MemoryConfigOverride`.
    - `2-cookie.md`: Gorilla `CookieStore` (`keyPairs`, key rotation, `CookieStoreConfigOverride`).
    - `3-filesystem.md`: Gorilla `FilesystemStore` (`path`, `maxLength`, `keyPairs`, `FilesystemStoreConfigOverride`).
  - `docs/7-templates.md`: HTML Template engine (`pkg/template/html`), Go `{{block}}`/`{{define}}`/`{{template}}` layouts & nested layouts, partials, `include`/`toHTML`, YAML configuration (`rays.echo.servers.<server>.template`), `EchoTemplateFS` (`embed.FS`), `html.TemplateConfig`, automatic `rays/pkg/web.FuncMapper` / `LocaleFuncMap` discovery, custom `echo.Renderer` Beams, and rendering in `EchoController`.
  - `docs/8-validation.md`: Request & struct validation — built-in default `go-playground/validator/v10` validator (`ConditionalOnMissingBeam`), integrating `rays/pkg/i18n` (`MessageSource`, `LocaleContextHolder`, `MessageSourceValidator`, `LocaleFuncMap`, localized `TranslateValidationErrors`), custom global & per-`EchoServer` `echo.Validator` Beams, `EchoConfig` override, and automatic validation in `FormLoginFilter`.

---

## 10. GitHub Workflows & Release Automation (`.github/workflows/`)

Aligning `.github/workflows/` with `rays-fiber/.github/workflows/` to support multi-module releases (root + `pkg/middleware/extras/otel`, plus any future session driver sub-modules) and the `main` / `next` (prerelease) branch model:

1. **`release.yml`**:
   - Upgrade from the basic single-step workflow to `rays-fiber`'s two-job pipeline:
     - **Job 1 (`release-please`)**: Runs on `push` to `main` and `next` using `RELEASE_APP_ID` / `RELEASE_APP_PRIVATE_KEY` (`actions/create-github-app-token`) and `googleapis/release-please-action` (selecting `release-please-next-config.json` / `.release-please-next-manifest.json` on `next`, and `release-please-config.json` / `.release-please-manifest.json` on `main`). Creates a **draft** GitHub release first (`skip-github-pull-request: true`), persists release identity via `actions/cache` so job reruns stay idempotent, and otherwise opens/updates the Release PR (`skip-github-release: true`).
     - **Job 2 (`tag-submodules`)**: Runs on `workflow_dispatch` (with `tag_name` input for backfilling tags) or after `release-please` creates a release. Dynamically discovers all Go sub-modules (`*/go.mod`) via the GitHub Git Trees API, creates `<submodule>/<tag_name>` tags (e.g. `pkg/middleware/extras/otel/v0.1.0` or `v0.1.0-rc.1`), and then publishes the draft root release (`draft=false`, setting `make_latest=false` for prereleases and `make_latest=legacy` for stable releases).
     - **Improvement over `rays-fiber`**: Filter out `docs/` in addition to `vendor/` in the submodule discovery `jq` query (`(.path | startswith("vendor/") | not) and (.path | startswith("docs/") | not)`), so the Hugo theme module `docs/go.mod` is not tagged as a Go library submodule.
2. **`release-please-config.json`** & **`release-please-next-config.json`**:
   - Mirror `rays-fiber`'s `versioning: "prerelease"` + `draft: true` settings on both `main` (`prerelease: false`) and `next` (`prerelease: true`, `prerelease-type: "rc.1"`, `skip-changelog: true`) so `main` cleanly promotes out of prereleases and `next` tracks `rc.*` candidates.
   - Add `"extra-files": [{ "type": "generic", "path": "pkg/middleware/extras/otel/go.mod" }]` to both configs (paired with `// x-release-please-version` on the `rays-echo` requirement in `pkg/middleware/extras/otel/go.mod`), so submodule dependency versions stay synchronized on every release and prerelease PR.
3. **`hugo.yml`**:
   - Fix tag glob pattern on line 6 from `'^v[0-9]+.[0-9]+.[0-9]+$'` (invalid regex anchors in GitHub Actions glob filter) to `'v[0-9]+.[0-9]+.[0-9]+'` (matching `rays-fiber`).
4. **`codecov.yml`**:
   - Fix `slug` from `BeamFoundry/rays` to `BeamFoundry/rays-echo`.

---

## 11. Testing Utilities & Verification Plan (Exact 100% Coverage Gate)

All test suites MUST use **Ginkgo v2**, **Gomega**, and **`github.com/BeamFoundry/rays/pkg/testing`** (for automatic per-`It()` container resets, default logging/output setup, `AddBeamFor`, `GetContainer()`, `GetBeamScopedInstance`, `LoadConfigAt`, etc.), passing the exact 100% statement coverage gate enforced by `make test` (`scripts/check-coverage.awk`) across every package and sub-module.

### 11.1 `pkg/testing`
- `CookieJar` & `TestClient` wrapping `*echo.Echo` via `httptest.NewRecorder()` + `app.ServeHTTP(rec, req)` (`GET`, `POST`, `CookieJar`, `GetCookieValue`).
- `TestSecurityAppConfigCustomizer` implementing `EchoConfig` / `EchoTemplateFS`: configures embedded `testdata/views/login.html` rendering via `pkg/template/html` (and works with both auto-wired `i18n.MessageSourceValidator` and default `echo.Validator`).
- `TestSecurityAppHandlers` / `TestSecurityPathAppHandlers` test fixtures.

### 11.2 Automated Test Suites (Exact 100% Statement Coverage)
1. **`internal/autoconfig` (`autoconfig_test.go`)**:
   - Verifies embedded defaults from `internal/autoconfig/config/*.yaml` (`rays.echo.servers.primary.address`, `rays.echo.sessions.primary`).
   - Verifies `EchoAutoConfiguration.SecurityEngine` does NOT register `SecurityEngine` or start a server when only global `EchoPathFilter`s and unannotated `HttpSecurity` exist, or when profile-gated `EchoController`s are inactive (`SetActiveProfiles([]string{"fiber"})`).
   - Verifies `SecurityEngine` (`"rays.echo"`) registers and starts the server when a plain `Controller`, active profile-gated `EchoController`, path-mapped `EchoPathFilter`, or `EchoServer`-annotated `HttpSecurity` is present.
   - Verifies multi-framework coexistence: when another `SecurityEngine` (e.g., `DefaultSecurityEngine{}.New("rays.fiber")`) is registered alongside `"rays.echo"`, `EchoServer`-annotated `HttpSecurity` initializes cleanly while unannotated `HttpSecurity` fails fast with `AmbiguousSecurityServer`.
2. **`internal/controllers`**:
   - `EchoServerEvaluator` (`DerivedBeamAttributeEvaluator`): untagged `EchoServer` → `"primary"` / `"rays.echo.primary"`, named `EchoServer` → `"api"` / `"rays.echo.api"`, conflicting `Server` + `EchoServer` rejection.
   - `ControllerMethod` signature detection & invocation (direct methods, zero-reflection fast path, annotated methods, factory methods, nil factory returns, invalid methods).
   - `EchoController` & `EchoPathFilter` routing, `RequestMapping` path/method combinations (`GET`, `POST`, `ALL`, group prefix, invalid method error, missing path error, zero-method controller), multi-server (`EchoServer` tag + `EchoAppProvider.Provide(reflect.Type)` + `InvalidServerName` error), `EchoConfig` & `EchoStartConfig` (including `ServerTLSProvider` / `ServerTLSCustomizer`), graceful `Run` + `Shutdown` on ephemeral port `:0`.
   - **Per-controller `EchoErrorHandler` (`error_handler_test.go`)**:
     - Controller `EchoErrorHandler` overrides both `EchoConfig.HTTPErrorHandler` and `echo.DefaultHTTPErrorHandler(false)` for endpoint handler errors, controller middleware errors, and method middleware errors.
     - Fallback to `EchoConfig.HTTPErrorHandler` and `echo.DefaultHTTPErrorHandler(false)` when `ErrorHandler()` returns `nil`, when controller does not implement `EchoErrorHandler`, and for unmatched `404` routes.
     - Methodless controller scoping: own-middleware errors (pre and post `next`, plus panics and error wrapping) use the controller's `EchoErrorHandler`; downstream routes, unmatched `404` routes, and later controllers with their own `EchoErrorHandler` are never hijacked; empty methodless controllers do not hijack `ErrNotFound`.
     - Multi-server support: per-controller `EchoErrorHandler` + `EchoConfig` fallback on secondary servers.
   - **Validator auto-wiring (`validator_test.go`)**:
     - Default `go-playground/validator/v10` fallback validator active when no custom validator is registered (`c.Validate` pass & fail).
     - Registering a `rays/pkg/i18n.MessageSourceValidator` Beam disables the default validator via `ConditionalOnMissingBeam`, wires it onto primary and secondary servers, validates structs, and translates errors via `TranslateValidationErrors` for active `LocaleContextHolder` locales.
     - Custom per-`EchoServer` `echo.Validator` Beam and explicit `EchoConfig` override precedence.
   - **Template configuration auto-wiring (`template_config_test.go`)**:
     - YAML `rays.echo.servers.<server>.template` configuration (local directory, extension, layouts, delims, reload, `contextKeys`).
     - `EchoTemplateFS` (`embed.FS`), `html.TemplateConfig`, and automatic `web.FuncMapper` + `web.LocaleFuncMap` discovery (`translate` in rendered HTML).
     - Custom `echo.Renderer` Beam and explicit `EchoConfig` override precedence across primary and secondary servers.
   - `EchoHandler`, `EchoPreHandler`, and `EchoFilterHandler` (`echo.WrapMiddleware`) execution order and controller/method middleware deduplication.
   - `EchoPreTxHandler` + `TransactionManager` context binding order (with and without `HttpSecurity`).
   - `SecurityEventFilter` skipping: verify `PreAuthenticationFilter` (`BasicAuth`, `KeyAuth`) and `PostAuthorisationFilter` (`Session`, `Csrf`) run normally without `HttpSecurity` and are skipped when `HttpSecurity` is present.
   - `utils.go` (`HasRequestMappingPath`, `HasMappedPathFilter`, `CopyPrivateToPublic` including pointer fields and mismatched field types).
3. **`pkg/template/html`**:
   - Local directory (`html.New`) and `fs.FS`/`embed.FS` (`html.NewFS`) loading & rendering.
   - Layouts with `{{block}}`/`{{define}}`, multi-level nested layouts, partials, dynamic `{{include}}`, `{{toHTML}}`, custom `AddFunc`/`AddFuncMap`, custom `Delims`, `Reload(true)` hot-reloading, `SetContextKeys` context propagation (non-mutating), error paths (missing template, missing layout, invalid template syntax), and concurrent rendering under `-race`.
4. **`internal/security`**:
   - `EchoSecurityRouter` & `EchoSecurityHandler` unit tests covering every branch (error handling, write, cookies, headers, TLS connection state with/without TLS and nil context, `BindBody` + validation success & error, redirect, `RenderView` with/without `Csrf`, `Next()` with/without next handler, session value/refresh/reset).
   - Full `HttpSecurity` integration flows: `BasicAuth`, `FormLogin` (redirect to `/login`, CSRF via form & header, validation error with & without `i18n.MessageSourceValidator`, invalid credentials, valid login, session fixation refresh, protected route access, `/logout` reset), `SessionCreationPolicy` (`STATELESS`, `IF_REQUIRED`, `NEVER`, `ALWAYS`), `Csrf().Disable()`, `WithContext` error path when proxy type or `securityContextHolder` is invalid.
5. **`pkg/sessions` & `pkg/sessions/drivers/{memory,gorilla}`**:
   - `SessionStoreProviderService` driver resolution (`""`, `"default"`, `"memory"`, `"memory:primary"`, `"cookie:primary"`, `"filesystem:primary"`, cache hits, unknown-driver fallback).
   - `MemoryStore` unit tests: get/new/save, persistence across requests, `MaxAge == 0` session cookie, `MaxAge < 0` deletion, TTL expiration, `Delete(id)`, GC tick & `Close()`/`Shutdown()`, nil options default, concurrent access under `-race`.
   - `gorilla` driver tests: `CookieStore` and `FilesystemStore` configuration via YAML + `CookieStoreConfigOverride` / `FilesystemStoreConfigOverride` + `rays.echo.sessions.primary` switching + fallback to `"primary"` instance.
6. **`pkg/middleware` & `pkg/middleware/extras/otel`**:
   - Dedicated specs for `Session`, `Csrf`, `BasicAuth`, `KeyAuth`, `samesite.go`, `internal/config.go`, and every single built-in Echo v5 middleware exercising every YAML property, `EchoServer` fallback/override, and every customizer interface (`*Skipper`, callbacks, `*Config`, `*SecurityConfig`).
   - `pkg/middleware/extras/otel` suite: span & metric recording with in-memory OTel SDK exporters, `PreTxBinding` order with `TransactionManager`, `capturedContextKeys` (`httpPolicy`) + `logMissingContextKeys`, injected OTel providers vs parent-interface overrides, and all customizer interfaces.
7. **Validation & Quality-Gate Verification (via Imported `Makefile`)**:
   - Run `make validate` (`pre-commit` → `vet` → `mod-check` → `lint` → silent `test` with `--race --covermode=atomic` + `scripts/check-coverage.awk` enforcing exact **100%** statement coverage), `make check` (read-only CI parity), and `make build-check` (cross-OS `CGO_ENABLED=0` builds) across both the root module and `pkg/middleware/extras/otel`.
   - Docs build check: `hugo --minify` in `docs/` (if `hugo` is installed locally) and JSON/YAML syntax verification for `.github/workflows/*`.
