---
title: "Proxy"
weight: 12
---

# Proxy

Reverse proxy middleware wrapping Echo v5's `ProxyWithConfig`.

## Customization Interfaces

- `ProxySkipper` (`ProxySkipper() middleware.Skipper`)
- `ProxyBalancer` (`ProxyBalancer() middleware.ProxyBalancer`)
- `ProxyTransport` (`ProxyTransport() http.RoundTripper`)
- `ProxyModifyResponse` (`ProxyModifyResponse() func(*http.Response) error`)
- `ProxyRetryFilter` (`ProxyRetryFilter() func(*echo.Context, error) bool`)
- `ProxyErrorHandler` (`ProxyErrorHandler() func(*echo.Context, error) error`)
- `ProxyConfig` (`ProxyConfig(*middleware.ProxyConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        proxy:
          retryCount: 0
          rewrite: {}
          contextKey: "target"
```
