---
title: "BodyDump"
weight: 3
---

# BodyDump

Captures request and response payloads for auditing or debugging, wrapping Echo v5's `BodyDumpWithConfig`.

## Customization Interfaces

- `BodyDumpSkipper` (`BodyDumpSkipper() middleware.Skipper`)
- `BodyDumpHandler` (`BodyDumpHandler() middleware.BodyDumpHandler`)
- `BodyDumpConfig` (`BodyDumpConfig(*middleware.BodyDumpConfig)`)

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
