---
title: "Session"
weight: 21
---

# Session

Gorilla `sessions.Store`-backed session middleware (`pkg/middleware/session.go`) supporting automatic `Response.Before` single-save of the configured default session via `MarkSessionDirty(c)`.

> **Default vs. named sessions:** `MarkSessionDirty(c)` automatically persists **only** the middleware's configured default session (retrieved via `SessionFromContext(c)`). When modifying a separate named session obtained with `GetSession("cart", c)`, callers must explicitly save it via `sess.Save(c.Request(), c.Response())`.

> **Security Integration:** Implements `PostAuthorisationFilter`. Automatically skipped when embedded alongside `rays-web-security` `HttpSecurity` and managed by `EchoSecurityAppHandler` (customize via `SessionSecurityConfig`).

## Context Helpers

- `middleware.SessionFromContext(c *echo.Context) (*sessions.Session, error)`
- `middleware.GetSession(name string, c *echo.Context) (*sessions.Session, error)`
- `middleware.MarkSessionDirty(c *echo.Context)`
- `middleware.SessionStoreFromContext(c *echo.Context) sessions.Store`

## Customization Interfaces

- `SessionSkipper` (`SessionSkipper() middleware.Skipper`)
- `SessionStoreOverride` (`SessionStore() sessions.Store`)
- `SessionConfig` (`SessionConfig(*middleware.SessionMiddlewareConfig)`)
- `SessionSecurityConfig` (`SessionSecurityConfig(server string, config *middleware.SessionMiddlewareConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        session:
          store: null # null / "default" uses rays.echo.sessions.primary
          cookieName: "sessionid"
          cookieDomain: ""
          cookiePath: ""
          cookieSameSite: ""
          cookieMaxAge: null
          cookieSecure: null
          cookieHTTPOnly: null
          cookiePartitioned: null
```
