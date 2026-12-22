---
title: "RequestLogger"
weight: 18
---

# RequestLogger

Structured HTTP request logging middleware wrapping Echo v5's `RequestLoggerWithConfig`. By default logs structured entries via Rays' injected `Logging` service.

## Customization Interfaces

- `RequestLoggerSkipper` (`RequestLoggerSkipper() middleware.Skipper`)
- `RequestLoggerBeforeNextFunc` (`RequestLoggerBeforeNextFunc() func(*echo.Context)`)
- `RequestLoggerLogValuesFunc` (`RequestLoggerLogValuesFunc() func(*echo.Context, middleware.RequestLoggerValues) error`)
- `RequestLoggerConfig` (`RequestLoggerConfig(*middleware.RequestLoggerConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        requestLogger:
          handleError: false
          logLatency: true
          logProtocol: false
          logRemoteIP: true
          logHost: false
          logMethod: true
          logURI: true
          logURIPath: false
          logRoutePath: false
          logRequestID: false
          logReferer: false
          logUserAgent: false
          logStatus: true
          logContentLength: false
          logResponseSize: false
          logHeaders: []
          logQueryParams: []
          logFormValues: []
```
