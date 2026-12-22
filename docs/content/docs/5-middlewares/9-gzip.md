---
title: "Gzip"
weight: 9
---

# Gzip

Compresses HTTP responses with gzip, wrapping Echo v5's `GzipWithConfig`.

## Customization Interfaces

- `GzipSkipper` (`GzipSkipper() middleware.Skipper`)
- `GzipConfig` (`GzipConfig(*middleware.GzipConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        gzip:
          level: -1
          minLength: 0
```
