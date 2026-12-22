---
title: "Static"
weight: 22
---

# Static

Serves static files from disk or an `fs.FS`, wrapping Echo v5's `StaticWithConfig`.

## Customization Interfaces

- `StaticSkipper` (`StaticSkipper() middleware.Skipper`)
- `StaticFilesystem` (`StaticFilesystem() fs.FS`)
- `StaticConfig` (`StaticConfig(*middleware.StaticConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        static:
          root: "."
          index: "index.html"
          html5: false
          browse: false
          ignoreBase: false
          enablePathUnescaping: false
          directoryListTemplate: ""
```
