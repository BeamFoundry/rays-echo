---
title: "BodyLimit"
weight: 4
---

# BodyLimit

Limits the maximum request body size in bytes, wrapping Echo v5's `BodyLimitWithConfig`.

## Customization Interfaces

- `BodyLimitSkipper` (`BodyLimitSkipper() middleware.Skipper`)
- `BodyLimitConfig` (`BodyLimitConfig(*middleware.BodyLimitConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        bodyLimit:
          limitBytes: 2097152 # 2MB
```
