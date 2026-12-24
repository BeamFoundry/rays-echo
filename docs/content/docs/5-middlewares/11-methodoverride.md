---
title: "MethodOverride"
weight: 11
---

# MethodOverride

Pre-routing middleware (`EchoPreHandler`) wrapping Echo v5's `MethodOverrideWithConfig`. Registered via `app.Pre(...)` on global `EchoPathFilter`s.

## Customization Interfaces

- `MethodOverrideSkipper` (`MethodOverrideSkipper() middleware.Skipper`)
- `MethodOverrideGetter` (`MethodOverrideGetter() middleware.MethodOverrideGetter`)
- `MethodOverrideConfig` (`MethodOverrideConfig(*middleware.MethodOverrideConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        methodOverride:
          header: "X-HTTP-Method-Override"
```
