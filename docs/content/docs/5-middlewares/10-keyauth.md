---
title: "KeyAuth"
weight: 10
---

# KeyAuth

API key / bearer token authentication middleware wrapping Echo v5's `KeyAuthWithConfig`.

> **Security Integration:** Implements `PreAuthenticationFilter`. Automatically skipped when `rays-web-security` `HttpSecurity` is active on the server.

> **Required validator:** Echo v5 does not provide a default `KeyAuth` validator and panics if `Validator` is nil. Supply one by implementing `KeyAuthValidator` on the parent struct or by setting `cfg.Validator` in `KeyAuthConfig`.

## Customization Interfaces

- `KeyAuthSkipper` (`KeyAuthSkipper() middleware.Skipper`)
- `KeyAuthValidator` (`KeyAuthValidator() middleware.KeyAuthValidator`) — **required** unless `Validator` is set in `KeyAuthConfig`
- `KeyAuthErrorHandler` (`KeyAuthErrorHandler() middleware.KeyAuthErrorHandler`)
- `KeyAuthConfig` (`KeyAuthConfig(*middleware.KeyAuthConfig)`)

```go
type ProtectedAPI struct {
	EchoController
	RequestMapping `Path:"/api"`
	KeyAuth
}

var _, _ = any(&ProtectedAPI{}).(Stereotype)

func (this *ProtectedAPI) KeyAuthValidator() echomw.KeyAuthValidator {
	return func(c *echo.Context, key string, source echomw.ExtractorSource) (bool, error) {
		return key == "expected-api-key", nil
	}
}
```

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
