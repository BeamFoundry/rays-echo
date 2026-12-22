---
title: "RequestID"
weight: 17
---

# RequestID

Generates or propagates a unique request identifier header, wrapping Echo v5's `RequestIDWithConfig`.

## Customization Interfaces

- `RequestIDSkipper` (`RequestIDSkipper() middleware.Skipper`)
- `RequestIDGenerator` (`RequestIDGenerator() func() string`)
- `RequestIDHandler` (`RequestIDHandler() func(*echo.Context, string)`)
- `RequestIDConfig` (`RequestIDConfig(*middleware.RequestIDConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        requestID:
          targetHeader: "X-Request-Id"
```
