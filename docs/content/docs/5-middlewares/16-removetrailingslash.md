---
title: "RemoveTrailingSlash"
weight: 16
---

# RemoveTrailingSlash

Pre-routing middleware (`EchoPreHandler`) wrapping Echo v5's `RemoveTrailingSlashWithConfig`. Registered via `app.Pre(...)` on global `EchoPathFilter`s.

## Customization Interfaces

- `RemoveTrailingSlashSkipper` (`RemoveTrailingSlashSkipper() middleware.Skipper`)
- `RemoveTrailingSlashConfig` (`RemoveTrailingSlashConfig(*middleware.RemoveTrailingSlashConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        removeTrailingSlash:
          redirectCode: 0
```
