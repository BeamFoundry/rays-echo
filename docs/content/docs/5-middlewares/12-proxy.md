---
title: "Proxy"
weight: 12
---

# Proxy

Reverse proxy middleware wrapping Echo v5's `ProxyWithConfig`.

> **Required balancer & ordering:** `Proxy` does not configure a default balancer and panics if `Balancer` is nil. Supply one by implementing `ProxyBalancer` on the parent struct or by setting `cfg.Balancer` in `ProxyConfig`. `Proxy` also implements `EchoPostSecurityHandler`, so on `EchoPathFilter` it is registered **after** `SecurityFilterChain`.

## Customization Interfaces

- `ProxySkipper` (`ProxySkipper() middleware.Skipper`)
- `ProxyBalancer` (`ProxyBalancer() middleware.ProxyBalancer`) — **required** unless `Balancer` is set in `ProxyConfig`
- `ProxyTransport` (`ProxyTransport() http.RoundTripper`)
- `ProxyModifyResponse` (`ProxyModifyResponse() func(*http.Response) error`)
- `ProxyRetryFilter` (`ProxyRetryFilter() func(*echo.Context, error) bool`)
- `ProxyErrorHandler` (`ProxyErrorHandler() func(*echo.Context, error) error`)
- `ProxyConfig` (`ProxyConfig(*middleware.ProxyConfig)`)

```go
type UpstreamProxy struct {
	EchoPathFilter
	RequestMapping `Path:"/upstream"`
	Proxy
}

var _, _ = any(&UpstreamProxy{}).(Stereotype)

func (this *UpstreamProxy) ProxyBalancer() echomw.ProxyBalancer {
	target, _ := url.Parse("http://127.0.0.1:9000")
	return echomw.NewRoundRobinBalancer([]*echomw.ProxyTarget{{URL: target}})
}
```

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
