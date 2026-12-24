---
title: "CORS"
weight: 6
---

# CORS

Cross-Origin Resource Sharing middleware wrapping Echo v5's `CORSWithConfig`.

## Customization Interfaces

- `CorsSkipper` (`CorsSkipper() middleware.Skipper`)
- `CorsAllowOriginFunc` (`CorsAllowOriginFunc() func(*echo.Context, string) (string, bool, error)`)
- `CorsConfig` (`CorsConfig(*middleware.CORSConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        cors:
          allowOrigins:
            - "*"
          allowMethods: []
          allowHeaders: []
          allowCredentials: false
          exposeHeaders: []
          maxAge: 0
```
