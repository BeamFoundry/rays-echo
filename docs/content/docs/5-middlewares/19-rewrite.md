---
title: "Rewrite"
weight: 19
---

# Rewrite

Pre-routing middleware (`EchoPreHandler`) wrapping Echo v5's `RewriteWithConfig`. Registered via `app.Pre(...)` on global `EchoPathFilter`s.

## Customization Interfaces

- `RewriteSkipper` (`RewriteSkipper() middleware.Skipper`)
- `RewriteConfig` (`RewriteConfig(*middleware.RewriteConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        rewrite:
          rules: {}
```
