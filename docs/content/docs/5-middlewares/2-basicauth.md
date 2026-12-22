---
title: "BasicAuth"
weight: 2
---

# BasicAuth

HTTP Basic authentication middleware wrapping Echo v5's `BasicAuthWithConfig`.

> **Security Integration:** Implements `PreAuthenticationFilter`. Automatically skipped when `rays-web-security` `HttpSecurity` is active on the server.

## Customization Interfaces

- `BasicAuthSkipper` (`BasicAuthSkipper() middleware.Skipper`)
- `BasicAuthValidator` (`BasicAuthValidator() middleware.BasicAuthValidator`)
- `BasicAuthConfig` (`BasicAuthConfig(*middleware.BasicAuthConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        basicauth:
          users:
            admin: null # null password users are ignored
          realm: "Restricted"
          allowedCheckLimit: 1
```
