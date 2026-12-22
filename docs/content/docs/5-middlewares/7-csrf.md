---
title: "CSRF"
weight: 7
---

# CSRF

Cross-Site Request Forgery protection middleware wrapping Echo v5's `CSRFWithConfig`.

> **Security Integration:** Implements `PostAuthorisationFilter`. Automatically skipped when embedded alongside `rays-web-security` `HttpSecurity` and managed by `EchoSecurityAppHandler` (customize via `CsrfSecurityConfig`).

## Customization Interfaces

- `CsrfSkipper` (`CsrfSkipper() middleware.Skipper`)
- `CsrfAllowSecFetchSite` (`CsrfAllowSecFetchSite() func(*echo.Context) (bool, error)`)
- `CsrfGenerator` (`CsrfGenerator() func() string`)
- `CsrfErrorHandler` (`CsrfErrorHandler() func(*echo.Context, error) error`)
- `CsrfConfig` (`CsrfConfig(*middleware.CSRFConfig)`)
- `CsrfSecurityConfig` (`CsrfSecurityConfig(server string, config *middleware.CSRFConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        csrf:
          tokenLength: 32
          tokenLookup: "header:X-CSRF-Token"
          contextKey: "csrf"
          cookieName: "_csrf"
          cookieDomain: ""
          cookiePath: ""
          cookieMaxAge: 86400
          cookieSecure: false
          cookieHTTPOnly: false
          cookieSameSite: "Lax"
          trustedOrigins: []
```
