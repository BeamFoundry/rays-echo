# AGENTS.md — BeamFoundry Rays Echo Guide

This guide summarizes the architecture, conventions, APIs, testing rules, and `Makefile` workflow of **BeamFoundry Rays Echo** (`github.com/BeamFoundry/rays-echo`, Go 1.27+), the Echo v5 (`github.com/labstack/echo/v5`) web framework adapter for **BeamFoundry Rays** (`github.com/BeamFoundry/rays`).

---

## 1. General Conventions

- **Dot Imports for Core & Lang**: Application and adapter packages conventionally dot-import Rays `pkg/core`, `pkg/lang`, `pkg/web`, and `rays-echo/pkg/core`:
  ```go
  import (
      "github.com/labstack/echo/v5"

      . "github.com/BeamFoundry/rays-echo/pkg/core"
      . "github.com/BeamFoundry/rays/pkg/core"
      . "github.com/BeamFoundry/rays/pkg/lang"
      . "github.com/BeamFoundry/rays/pkg/web"
  )
  ```
- **Preventing Dead-Code Stripping**: Keep every `Stereotype` struct reachable by Go's runtime scanner via a package-level static assertion or the `stereotyper` code generator:
  ```go
  var _, _ = any(&MyController{}).(Stereotype)
  ```
- **Encapsulation**: Keep injected fields (`@:"Inject"`) and `ConfigurationProperties` fields unexported.
- **Autoconfig YAML Files (`internal/autoconfig/config/`)**: Default YAML files (`echo.yaml`, `echoMiddleware.yaml`, `echoSessions.yaml`) follow Rays' lowercase-leading, no-hyphen filename convention and are embedded via `rays.ApplicationContext().AddDefaultConfigFS(configFS)` in `internal/autoconfig/autoconfig.go`.
- **Workspace Development (`go.work`)**: Do **not** add `replace` directives for external or sibling repositories to `go.mod` — local sibling repos (`rays`, `rays-web-security`, `rays-fiber`, etc.) resolve through the parent `go.work` file. **Exception**: in-repo submodules (such as `pkg/middleware/extras/otel/go.mod`) intentionally use a relative parent `replace` (`replace github.com/BeamFoundry/rays-echo => ../../../..`, paired with a scoped `gomoddirectives` exclusion in `.golangci.yml`) so standalone `GOWORK=off` checks and CI always evaluate submodules against the local parent module.

---

## 2. Bootstrapping & Multi-Framework Coexistence

### Blank-Importing `rays-echo`

In `main.go`, blank-import `github.com/BeamFoundry/rays-echo` alongside `github.com/BeamFoundry/rays`:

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

### `EchoServer` Derived `BeamAttribute` & Coexistence with `rays-fiber`

`rays-echo` and `rays-fiber` can coexist in the same binary (either running side-by-side or gated via `ConditionalOnProfile`):

- **`EchoServer`** (`pkg/core`): A derived `core.Server` `BeamAttribute` evaluated by `EchoServerEvaluator` (`internal/controllers/server_attribute.go`):
  - Records `"EchoServer"` = `"<name>"` (default `"primary"`) for Echo-local grouping (`GroupBy=EchoServer,Default=primary`).
  - Records parent `"Server"` = `"rays.echo.<name>"` so framework-agnostic modules such as `rays-web-security` isolate Echo servers from `"rays.fiber.<name>"`.
  - Embedding conflicting server attributes (e.g., both `Server` and `EchoServer`) fails fast during `BeamBuilder.Build()`.
- **Conditional `SecurityEngine`**: `EchoAutoConfiguration.SecurityEngine` (`internal/autoconfig/autoconfig.go`) returns `DefaultSecurityEngine{}.New("rays.echo")` **only** when at least one `EchoControllerConfig`, path-mapped `EchoPathFilter`, or `EchoServer`-annotated `*HttpSecurity` is registered; otherwise it returns `nil` so an inactive Echo stack never collides with another framework.
- **Lazy Server Startup**: `DefaultEchoAppProvider.PostConstruct()` eagerly creates servers only when a path-mapped `EchoPathFilter` or `EchoServer`-annotated `*HttpSecurity` exists for that server. Controllers initialize their target server on demand via `EchoAppProvider.Provide(controllerType)`.
- **Single-Framework Ergonomics**: When only `rays-echo` is active, plain `Controller` and unannotated `*HttpSecurity` Beams work automatically. When both `rays-echo` and `rays-fiber` are active, use `EchoController` / `FiberController` and `EchoServer` / `FiberServer`.

---

## 3. Core Architecture & APIs (`pkg/core`, `internal/controllers`)

### Controllers (`EchoController`) & Handler Signatures

Embed `EchoController` (or `Controller` in single-framework apps) with an optional struct-level `RequestMapping` `Path` and method-level anonymous struct arguments containing `RequestMapping` (`Path`, `Method`) and optional method-scoped middlewares.

Supported endpoint method signatures (after the optional anonymous annotation struct):

| Variant | Signature | Dispatch |
| :--- | :--- | :--- |
| Canonical | `func(*echo.Context) error` | Zero-reflection bound method when unannotated; stack-allocated `[3]reflect.Value` when annotated |
| Canonical void | `func(*echo.Context)` | Wrapped to return `nil` |
| Standard HTTP func | `func(http.ResponseWriter, *http.Request)` | Wrapped via `echo.WrapHandler` |
| Standard HTTP factory | `func() http.Handler` / `func() http.HandlerFunc` | Called once at startup, wrapped via `echo.WrapHandler` |
| Annotated factories | `func(_ struct{...}) echo.HandlerFunc` / `func(*echo.Context)` / `func(http.ResponseWriter, *http.Request)` | Called once at startup — zero per-request reflection overhead |

### Path Filters (`EchoPathFilter`) & Middleware Interfaces

- **`EchoHandler`** (`Handler() echo.MiddlewareFunc`): Embeddable native Echo v5 middleware.
- **`EchoPreHandler`** (`EchoHandler` + `PreRouting()`): Pre-routing middlewares (`Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`) registered via `app.Pre(...)` on global and path-scoped `EchoPathFilter`s.
- **`EchoPostSecurityHandler`** (`EchoHandler` + `PostSecurity()`): Terminal middlewares (`Proxy`, `Static`) registered **after** `SecurityFilterChain` so protected paths are authorized before the filter can answer or forward requests.
- **`EchoPreTxHandler`** (`EchoHandler` + `PreTxBinding()`): Context-enriching middlewares (e.g., `Otel`) guaranteed to execute **before** `TransactionManager.SetContext`.
- **`EchoFilterHandler`** (`Filter(http.Handler) http.Handler`): Standard `net/http` middlewares adapted via `echo.WrapMiddleware`, supported on `EchoPathFilter`, `EchoController`, and method annotation structs.

### Per-Controller Error Handling (`EchoErrorHandler`)

Controllers may implement `EchoErrorHandler` (`ErrorHandler() echo.HTTPErrorHandler`). Error resolution follows a strict 3-tier precedence:

1. **Controller `EchoErrorHandler`**: Handles errors from the controller's endpoints, controller middlewares, and method middlewares.
2. **Server `EchoConfig`**: Falls back to `config.HTTPErrorHandler` when `ErrorHandler()` returns `nil`, is not implemented, or for unmatched `404` routes.
3. **Echo v5 Default**: Falls back to `echo.DefaultHTTPErrorHandler(false)`.

Methodless controllers with a `RequestMapping` `Path` and middlewares scope their `EchoErrorHandler` exclusively to their own middlewares (pre-`next`, post-`next`, and panics) without hijacking downstream route errors, unmatched `404`s, or downstream controllers with their own `EchoErrorHandler`.

### Server Customization & `EchoAppProvider`

- **`EchoConfig`**: Customizes `*echo.Config` before `echo.NewWithConfig(...)` (`GroupBy=EchoServer,Default=primary`).
- **`EchoStartConfig`**: Customizes `*echo.StartConfig` (`Address`, `GracefulTimeout`, `TLSConfig`, `BeforeServeFunc`, etc.) and supports `rays-web-security/pkg/certs` `ServerTLSProvider` / `ServerTLSCustomizer`.
- **`EchoAppProvider.Provide(reflect.Type)`**: Resolves the `*echo.Echo` for a controller type (e.g., `reflect.TypeFor[*MyController]()`) or `"primary"` when `nil`, returning `InvalidServerName` if unconfigured.

---

## 4. Validation, HTML Templates, Sessions, Middlewares & Security

### Validation (`internal/controllers/validator.go`)

- `EchoAppServerConfig.resolveValidator` falls back to a `github.com/go-playground/validator/v10`-backed `echo.Validator` per server whenever no explicit validator is resolved for that server or `"primary"`.
- Because `rays/pkg/i18n.MessageSourceValidator` defines `Validate(any) error`, registering it as a Beam automatically takes precedence and wires it into Echo (including `rays-web-security`'s `FormLoginFilter` via `EchoSecurityHandler.BindBody`).
- Per-server `echo.Validator` Beams (`EchoServer`) and explicit `EchoConfig` overrides take precedence without disabling the fallback on other servers.

### HTML Templates (`pkg/template/html`)

- Zero-dependency Echo v5 `echo.Renderer` built on stdlib `html/template` and `io/fs` (`html.New`, `html.NewFS`), supporting Go `{{block}}`/`{{define}}`/`{{template}}` layouts, nested layouts, partials, `include`, `toHTML`, custom delimiters, hot reload, and non-mutating `*echo.Context` key propagation (`contextKeys`).
- Enabled automatically via `rays.echo.servers.<name>.template.enabled: true` or by registering an `EchoTemplateFS` Beam.
- Automatically discovers and registers all `rays/pkg/web.FuncMapper` Beams (including `web.LocaleFuncMap`) and invokes any `html.TemplateConfig` customizers.

### Sessions (`pkg/sessions`)

- Backed by `github.com/gorilla/sessions` (`v1.4.0`) with `SessionStoreProvider` and `SessionStoreEngine`.
- Built-in drivers (in-module under `pkg/sessions/drivers/`):
  - **`memory`** (default): In-memory `MemoryStore` without encryption/signing keys, with lazy expiry, background GC, and `Shutdown()` cleanup.
  - **`cookie`**: Gorilla `CookieStore` (`keyPairs`, `CookieStoreConfigOverride`).
  - **`filesystem`**: Gorilla `FilesystemStore` (`path`, `maxLength`, `keyPairs`, `FilesystemStoreConfigOverride`).
- Driver selection is configured via `rays.echo.sessions.primary` and per-server `rays.echo.servers.<name>.session.store` (`"default"`, `"<driver>"`, `"<driver>:<instance>"`).
- **Multi-Server & Revocation Notes**: By default, multiple Echo servers share the primary session store and `"sessionid"` cookie name (intentionally allowing shared authentication across listeners); configure distinct named store instances and/or `cookieName` values per server when isolated authentication realms are needed. Stateless `cookie` sessions cannot revoke previously copied cookies server-side on logout.

### Middlewares (`pkg/middleware`, `pkg/middleware/extras/otel`)

- **Security-marker middlewares**:
  - `PostAuthorisationFilter`: `Session`, `Csrf` (skipped when embedded if `HttpSecurity` is active; managed automatically by `EchoSecurityAppHandler`).
  - `PreAuthenticationFilter`: `BasicAuth`, `KeyAuth` (skipped when `HttpSecurity` is active).
- **Built-in Echo v5 middlewares**: `RequestLogger`, `Recover`, `CORS`, `RequestID`, `Secure`, `ContextTimeout`, `Gzip`, `Decompress`, `BodyLimit`, `BodyDump`, `RateLimiter`, `Static`, `Rewrite`, `Redirect`, `AddTrailingSlash`, `RemoveTrailingSlash`, `MethodOverride`, `Proxy`.
- **OpenTelemetry Sub-Module (`pkg/middleware/extras/otel`)**: Separate Go module wrapping `github.com/labstack/echo-otel/v5`, implementing `EchoPreTxHandler`, auto-injecting optional OTel `TracerProvider` / `MeterProvider` / `TextMapPropagator` Beams, and capturing configured Echo context keys (`httpPolicy` by default) as `echo.context.<key>` span attributes.
- Every middleware provides full Go docstrings documenting its default `ConfigurationProperties` YAML mapping, interfaces for all non-YAML-configurable properties, and a `<Name>Config` review interface.

---

## 5. Testing Conventions

- All test suites use **Ginkgo v2**, **Gomega**, **`github.com/BeamFoundry/rays/pkg/testing`** (auto-configures logging output and resets the container after each `It()`), and **`github.com/BeamFoundry/rays-echo/pkg/testing`** (`TestClient`, `CookieJar`, security fixtures).
- **Exact 100% statement coverage** is enforced across both the root module and `pkg/middleware/extras/otel` by `scripts/check-coverage.awk` (no `%.1f%%` rounding).
- Remember when passing YAML slices in `GetContainer().LoadConfigAt(...)` tests: pass `[]any{...}` (matching YAML unmarshaling), not `[]string{...}`.

---

## 6. Development Workflow & `Makefile` Targets

This repository uses a self-documenting `Makefile` (`.DEFAULT_GOAL := help`, `.NOTPARALLEL:`) imported from `rays` and extended to run across both the root module and the `pkg/middleware/extras/otel` sub-module. Run `make` or `make help` to view all targets.

### Toolchain Prerequisites

- **Go 1.27+** (with `CGO_ENABLED=1` and a C toolchain for default `--race` tests)
- **`golangci-lint` v2** (linters + `gofmt`, `gofumpt`, `goimports` formatters via `.golangci.yml`)
- **`ginkgo` v2** (resolved automatically from `go.mod` via `go run github.com/onsi/ginkgo/v2/ginkgo`)

Overridable Make variables: `GO`, `GOLANGCI_LINT`, `GINKGO`, `GINKGO_FLAGS`, `GOVULNCHECK_VERSION`, `GOVULNCHECK`, `COVERPROFILE`, `GOWORK_STANDALONE` (defaults to `off`; pass `GOWORK_STANDALONE=auto` during unpublished workspace development), `RELEASE_NO_FETCH`, `SKIP_VULNCHECK`.

### Target Reference

#### Pre-commit (Mutating)

| Target | Purpose |
| :--- | :--- |
| `make fix` | Run `go fix ./...` across root and submodules |
| `make fmt` | Format Go files with `golangci-lint fmt` across root and submodules |
| `make tidy` | Run `go mod tidy` across root and submodules (opt-in) |
| `make pre-commit` | Run `fix` then `fmt` |

#### Quality Gates (Read-Only — May Reject Code)

| Target | Purpose |
| :--- | :--- |
| `make vet` | Run `go vet ./...` across root and submodules |
| `make fmt-check` | Verify formatting matches `.golangci.yml` without modifying files |
| `make fix-check` | Verify no pending `go fix` rewrites exist |
| `make mod-check` | Verify module checksums and `go.mod`/`go.sum` tidiness (`GOWORK=off` by default) |
| `make lint` | Run `golangci-lint run` across root and submodules |
| `make test` | Run Ginkgo with `--race --covermode=atomic` and enforce exact **100%** statement coverage via `scripts/check-coverage.awk` across root and submodules |
| `make build-check` | Cross-compile (`linux/amd64`, `darwin/arm64`, `windows/amd64`, `CGO_ENABLED=0`) and compile `-tags=benchmark` across root and submodules |
| `make vulncheck` | Scan for reachable vulnerabilities with `govulncheck` |
| `make check` | Full offline read-only CI gate (`vet` → `fmt-check` → `fix-check` → `mod-check` → `lint` → `test`) |

#### Release Preflight (Read-Only)

| Target | Purpose |
| :--- | :--- |
| `make prerelease` | Preflight before cutting an RC on `next` (`scripts/release-preflight.sh prerelease`) |
| `make release` | Preflight before cutting a stable release on `main` (`scripts/release-preflight.sh release`) |

#### Informative & Workflow

| Target | Purpose |
| :--- | :--- |
| `make` / `make help` | Print categorized help |
| `make all` | Alias for `make check` |
| `make validate` | Apply `pre-commit`, then run `vet`, `mod-check`, `lint`, and silent `test` |
| `make benchmark` | Run opt-in `//go:build benchmark` benchmarks |
| `make coverage` | Print per-function and total coverage reports (auto-regenerates if stale) |
| `make deps-outdated` | List direct `go.mod` dependencies with newer versions available |
| `make clean` | Remove generated coverage artifacts across root and submodules |

### Dual-Branch & Release Workflow (`main` / `next`)

- **`main`** holds stable releases (`vX.Y.Z`), Dependabot updates, and hotfixes.
- **`next`** holds pre-releases (`vX.Y.Z-rc.N`) and ongoing feature development.
- Sync hotfixes/Dependabot commits from `main` to `next` using `git cherry-pick -x <sha>` (never rebase `next` across published RC tags).
- Run `make prerelease` on `next` before cutting an RC, and `make release` on `main` before merging a stable release PR.

### Recommended Agent Workflow

1. Iterate with focused package tests (`go run github.com/onsi/ginkgo/v2/ginkgo run ./internal/controllers`) and `make lint` / `make vet`.
2. Run `make validate` (or `make pre-commit && make check`) before completing work.
3. Maintain **exact 100% statement coverage** across all packages and submodules.
4. Never silence linter errors with blanket `//nolint` directives — `.golangci.yml` enforces specific linter names and explanations (`nolintlint`).
