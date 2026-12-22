---
title: "KeyAuth"
weight: 10
---

# KeyAuth

API key / bearer token authentication middleware wrapping Echo v5's `KeyAuthWithConfig`.

> **Security Integration:** Implements `PreAuthenticationFilter`. Automatically skipped when `rays-web-security` `HttpSecurity` is active on the server.

## Customization Interfaces

- `KeyAuthSkipper` (`KeyAuthSkipper() middleware.Skipper`)
- `KeyAuthValidator` (`KeyAuthValidator() middleware.KeyAuthValidator`)
- `KeyAuthErrorHandler` (`KeyAuthErrorHandler() middleware.KeyAuthErrorHandler`)
- `KeyAuthConfig` (`KeyAuthConfig(*middleware.KeyAuthConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        keyauth:
          keyLookup: "header:Authorization:Bearer "
          allowedCheckLimit: 1
          continueOnIgnoredError: false
```
