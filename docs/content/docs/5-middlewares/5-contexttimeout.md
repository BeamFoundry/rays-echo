---
title: "ContextTimeout"
weight: 5
---

# ContextTimeout

Applies a deadline to the request context, wrapping Echo v5's `ContextTimeoutWithConfig`.

## Customization Interfaces

- `ContextTimeoutSkipper` (`ContextTimeoutSkipper() middleware.Skipper`)
- `ContextTimeoutErrorHandler` (`ContextTimeoutErrorHandler() func(*echo.Context, error) error`)
- `ContextTimeoutConfig` (`ContextTimeoutConfig(*middleware.ContextTimeoutConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        contextTimeout:
          timeout: 30s
```
