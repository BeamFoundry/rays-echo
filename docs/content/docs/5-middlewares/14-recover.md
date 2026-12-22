---
title: "Recover"
weight: 14
---

# Recover

Recovers from handler panics and returns errors to Echo's `HTTPErrorHandler`, wrapping Echo v5's `RecoverWithConfig`.

## Customization Interfaces

- `RecoverSkipper` (`RecoverSkipper() middleware.Skipper`)
- `RecoverConfig` (`RecoverConfig(*middleware.RecoverConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        recover:
          stackSize: 4096
          disableStackAll: false
          disablePrintStack: false
```
