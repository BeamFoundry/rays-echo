---
title: "BodyDump"
weight: 3
---

# BodyDump

Captures request and response payloads for auditing or debugging, wrapping Echo v5's `BodyDumpWithConfig`.

> **Required handler:** Echo v5.5.0 requires a non-nil `Handler`; middleware construction panics if no handler is provided. Implement `BodyDumpHandler` on the parent struct or set `cfg.Handler` inside `BodyDumpConfig`.

## Customization Interfaces

- `BodyDumpSkipper` (`BodyDumpSkipper() middleware.Skipper`)
- `BodyDumpHandler` (`BodyDumpHandler() middleware.BodyDumpHandler`) — **required** unless `Handler` is set in `BodyDumpConfig`
- `BodyDumpConfig` (`BodyDumpConfig(*middleware.BodyDumpConfig)`)

```go
type AuditFilter struct {
	EchoPathFilter
	BodyDump
}

func (this *AuditFilter) BodyDumpHandler() echomw.BodyDumpHandler {
	return func(c *echo.Context, reqBody, resBody []byte) {
		// inspect or log reqBody / resBody
	}
}
```

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        bodyDump:
          maxRequestBytes: 5242880 # 5MB
          maxResponseBytes: 5242880 # 5MB
```
