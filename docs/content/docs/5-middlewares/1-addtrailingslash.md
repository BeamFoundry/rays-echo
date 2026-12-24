---
title: "AddTrailingSlash"
weight: 1
---

# AddTrailingSlash

Pre-routing middleware (`EchoPreHandler`) wrapping Echo v5's `AddTrailingSlashWithConfig`. Registered via `app.Pre(...)` on global `EchoPathFilter`s.

## Customization Interfaces

- `AddTrailingSlashSkipper` (`AddTrailingSlashSkipper() middleware.Skipper`)
- `AddTrailingSlashConfig` (`AddTrailingSlashConfig(*middleware.AddTrailingSlashConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        addTrailingSlash:
          redirectCode: 0
```
