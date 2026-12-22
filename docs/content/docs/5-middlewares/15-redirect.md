---
title: "Redirect"
weight: 15
---

# Redirect

Pre-routing middleware (`EchoPreHandler`) wrapping Echo v5's HTTPS and WWW redirect middlewares (`HTTPS`, `HTTPSWWW`, `HTTPSNonWWW`, `WWW`, `NonWWW`). Registered via `app.Pre(...)` on global `EchoPathFilter`s.

## Customization Interfaces

- `RedirectSkipper` (`RedirectSkipper() middleware.Skipper`)
- `RedirectConfig` (`RedirectConfig(*middleware.RedirectConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        redirect:
          mode: "HTTPS" # HTTPS | HTTPSWWW | HTTPSNonWWW | WWW | NonWWW
          code: 301
```
