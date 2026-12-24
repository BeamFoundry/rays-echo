---
title: "Security Integration"
weight: 2
---

# `rays-web-security` Integration & Multi-Framework Coexistence

`rays-echo` integrates natively with `github.com/BeamFoundry/rays-web-security`.

## Automatic Security Chain Wiring

When at least one `EchoController`, path-mapped `EchoPathFilter`, or `EchoServer`-annotated `*HttpSecurity` is registered:

1. `EchoAutoConfiguration` registers `DefaultSecurityEngine{}.New("rays.echo")`. Registering an `EchoController` alone activates the `SecurityEngine`, but does **not** initialize a security filter chain unless an `*HttpSecurity` Beam applies to that server.
2. When `HasHttpSecurity` is true for a server, `DefaultEchoAppProvider` binds `TransactionManager` context (when present), forges `EchoSecurityAppHandler`, and invokes `SecurityFilterChain.Initialize("rays.echo.<server>", handler)`.
3. `EchoSecurityAppHandler` configures `Session` (backed by `gorilla/sessions` with automatic `Response.Before` single-save) and `Csrf` (overriding `TokenLookup` to `"form:_csrf,header:X-Csrf-Token"` and storing `"Csrf"` in Echo's request context). `EchoSecurityHandler.RenderView` copies `"Csrf"` from context into `map[string]any` view data when absent; for ordinary controller `c.Render(...)` calls, the built-in HTML renderer propagates `"Csrf"` only when `"Csrf"` is listed in `contextKeys` and render data is `nil` or `map[string]any` (other types such as `map[string]string` or structs do not receive it).

## Security Filter Marker Behavior

When `HttpSecurity` is active on a server:

- **`PreAuthenticationFilter`** middlewares (`BasicAuth`, `KeyAuth`) embedded on `EchoPathFilter` or `EchoController` are automatically **skipped**.
- **`PostAuthorisationFilter`** middlewares (`Session`, `Csrf`) embedded on `EchoPathFilter` or `EchoController` are automatically **skipped** so they are never double-registered alongside the security filter chain.

Customize security-managed `Session` and `Csrf` via components implementing `SessionSecurityConfig` and `CsrfSecurityConfig`.

## Coexisting with `rays-fiber`

- **Single-framework app**: Unannotated `Controller` and unannotated `*HttpSecurity` work without extra annotations.
- **Multi-framework app**: Embed `EchoController` / `FiberController` and annotate `*HttpSecurity` Beams with `EchoServer` / `FiberServer`. Each framework namespaces its parent `"Server"` attribute (`"rays.echo.<name>"` vs `"rays.fiber.<name>"`).
- **Profile-gated frameworks**: Gating Echo controllers alone behind `ConditionalOnProfile` does not suppress the Echo stack if a path-mapped `EchoPathFilter` or an `EchoServer`-annotated `*HttpSecurity` remains active. Gate those components with `ConditionalOnProfile` as well so `EchoAutoConfiguration` does not register a `SecurityEngine` and no Echo servers start.

## TLS / mTLS & Form Validation

- Implement `certs.ServerTLSProvider` on an `EchoStartConfig` component to wire TLS into `echo.StartConfig.TLSConfig`. To customize TLS (for example, mTLS client-certificate verification), implement `certs.ServerTLSCustomizer` on the **same** `certs.ServerTLSProvider` component, and ensure it is the **first** provider to return a non-nil `*tls.Config` — an earlier provider returning a non-nil config wins and prevents subsequent providers or customizers from running.
- `EchoSecurityHandler.BindBody` calls `c.Bind` followed by `c.Validate`, so `FormLoginFilter` automatically enforces struct validation and localized `rays/pkg/i18n.MessageSourceValidator` error messages.
