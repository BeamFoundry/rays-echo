---
title: "Security Integration"
weight: 2
---

# `rays-web-security` Integration & Multi-Framework Coexistence

`rays-echo` integrates natively with `github.com/BeamFoundry/rays-web-security`.

## Automatic Security Chain Wiring

When at least one `EchoController`, path-mapped `EchoPathFilter`, or `EchoServer`-annotated `*HttpSecurity` is registered:

1. `EchoAutoConfiguration` registers `DefaultSecurityEngine{}.New("rays.echo")`.
2. `DefaultEchoAppProvider` binds `TransactionManager` context (when present), forges `EchoSecurityAppHandler`, and invokes `SecurityFilterChain.Initialize("rays.echo.<server>", handler)`.
3. `EchoSecurityAppHandler` configures `Session` (backed by `gorilla/sessions` with automatic `Response.Before` single-save) and `Csrf` (default `TokenLookup: "form:_csrf,header:X-Csrf-Token"`, propagating `"Csrf"` to Echo context and rendered views).

## Security Filter Marker Behavior

When `HttpSecurity` is active on a server:

- **`PreAuthenticationFilter`** middlewares (`BasicAuth`, `KeyAuth`) embedded on `EchoPathFilter` or `EchoController` are automatically **skipped**.
- **`PostAuthorisationFilter`** middlewares (`Session`, `Csrf`) embedded on `EchoPathFilter` or `EchoController` are automatically **skipped** so they are never double-registered alongside the security filter chain.

Customize security-managed `Session` and `Csrf` via components implementing `SessionSecurityConfig` and `CsrfSecurityConfig`.

## Coexisting with `rays-fiber`

- **Single-framework app**: Unannotated `Controller` and unannotated `*HttpSecurity` work without extra annotations.
- **Multi-framework app**: Embed `EchoController` / `FiberController` and annotate `*HttpSecurity` Beams with `EchoServer` / `FiberServer`. Each framework namespaces its parent `"Server"` attribute (`"rays.echo.<name>"` vs `"rays.fiber.<name>"`).
- **Profile-gated frameworks**: If Echo controllers are gated behind `ConditionalOnProfile` and inactive, `EchoAutoConfiguration` does not register a `SecurityEngine` and starts no Echo servers.

## TLS / mTLS & Form Validation

- Implement `certs.ServerTLSProvider` and/or `certs.ServerTLSCustomizer` on an `EchoStartConfig` component to wire TLS/mTLS into `echo.StartConfig.TLSConfig`.
- `EchoSecurityHandler.BindBody` calls `c.Bind` followed by `c.Validate`, so `FormLoginFilter` automatically enforces struct validation and localized `rays/pkg/i18n.MessageSourceValidator` error messages.
