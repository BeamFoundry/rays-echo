---
title: "HTML Templates"
weight: 7
---

# HTML Templates (`pkg/template/html`)

`rays-echo` ships with an idiomatic, zero-dependency Go `html/template` renderer implementing Echo v5's `echo.Renderer`.

## Features

- Standard Go `{{block}}` / `{{define}}` / `{{template}}` layouts and multi-level nested layouts.
- Partials, built-in `{{include}}` and `{{toHTML}}` helpers, custom delimiters (`Delims`), and hot reloading (`Reload(true)`).
- Thread-safe compiled template caching.
- Automatic non-mutating propagation of Echo context keys (e.g., `"Csrf"`) into template maps via `contextKeys`.

## YAML Configuration

Enable the template engine in YAML:

```yaml
rays:
  echo:
    servers:
      primary:
        template:
          enabled: true
          directory: "./views"
          extension: ".html"
          layouts:
            - layouts/main
            - partials/header
            - partials/footer
          leftDelim: "{{"
          rightDelim: "}}"
          reload: false
          contextKeys:
            - Csrf
```

## Embedded Templates (`EchoTemplateFS`) & `html.TemplateConfig`

Provide an `embed.FS` (or any `fs.FS`) via `EchoTemplateFS` and customize the engine via `html.TemplateConfig`:

```go
//go:embed views
var viewsFS embed.FS

type TemplateSetup struct {
	Component
}

var _, _ = any(&TemplateSetup{}).(Stereotype)

func (this *TemplateSetup) TemplateFS() fs.FS {
	sub, _ := fs.Sub(viewsFS, "views")
	return sub
}

func (this *TemplateSetup) TemplateConfig(engine *html.Engine) {
	engine.AddFunc("upper", strings.ToUpper)
}
```

> **Startup validation tip:** Templates load lazily on first render so `EchoConfig` customizers and runtime `AddFunc` registrations can run first. If you want startup to fail fast on a missing directory, malformed template syntax, or nonexistent configured default layout, call `engine.Load()` inside `TemplateConfig` (and handle or panic on error). Because `Load()` parses templates without executing them against runtime view models, exercise critical views in integration or smoke tests before routing traffic.

## Automatic `web.FuncMapper` & `LocaleFuncMap` Discovery

Any `rays/pkg/web.FuncMapper` Beam registered in the Rays container (including `web.LocaleFuncMap` for `translate`, `cardinal`, `ordinal`, and `ranges`, or Sprig function maps) is automatically merged into the auto-configured `*html.Engine`.

## Renderer Resolution Order

1. Explicit `config.Renderer` set inside an `EchoConfig` customizer.
2. Any registered `echo.Renderer` Beam (`EchoServer`-grouped, falling back to `"primary"`).
3. Auto-configured `*html.Engine` when `template.enabled: true` or an `EchoTemplateFS` Beam is present.
