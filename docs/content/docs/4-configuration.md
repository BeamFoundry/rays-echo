---
title: "Application Configuration"
weight: 4
---

# Application Configuration

Default server settings are embedded in `internal/autoconfig/config/echo.yaml` and can be overridden in your application's YAML files:

```yaml
rays:
  echo:
    servers:
      primary:
        address: ":1323"
        config:
          formParseMaxMemory: 33554432 # 32MB
          enablePathUnescapingStaticFiles: false
          noGroupAutoRegister404Routes: false
        start:
          listenerNetwork: "tcp4"
          gracefulTimeout: 10s
          hideBanner: false
          hidePort: false
        template:
          enabled: false
          directory: ""
          extension: ".html"
          layouts: []
          leftDelim: "{{"
          rightDelim: "}}"
          reload: false
          contextKeys:
            - Csrf
```

## Multi-Server Configuration

Define additional named servers under `rays.echo.servers.<name>` and target them with `EchoServer` (`Name:"<name>"`):

```yaml
rays:
  echo:
    servers:
      admin:
        address: ":1324"
```

Servers are initialized **lazily**: a configured server only starts if at least one controller, path-mapped `EchoPathFilter`, or `EchoServer`-annotated `HttpSecurity` targets it.

## Programmatic Customizers (`EchoConfig` & `EchoStartConfig`)

```go
type PrimaryEchoCustomizer struct {
	Component
	logger Logging `@:"Inject"`
}

var _, _ = any(&PrimaryEchoCustomizer{}).(Stereotype)

func (this *PrimaryEchoCustomizer) EchoConfig(cfg *echo.Config) {
	cfg.HTTPErrorHandler = func(c *echo.Context, err error) {
		code := http.StatusInternalServerError
		var sc echo.HTTPStatusCoder
		if errors.As(err, &sc) && sc.StatusCode() != 0 {
			code = sc.StatusCode()
		}
		this.logger.Error("HTTP request failed", "error", err, "status", code)
		_ = c.JSON(code, map[string]string{"error": http.StatusText(code)})
	}
}

func (this *PrimaryEchoCustomizer) EchoStartConfig(cfg *echo.StartConfig) {
	cfg.HideBanner = true
}
```

Embed `EchoServer` (`Name:"admin"`) on customizer components to scope them to a secondary server.
