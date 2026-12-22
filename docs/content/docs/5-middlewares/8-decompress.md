---
title: "Decompress"
weight: 8
---

# Decompress

Decompresses gzip-encoded request bodies safely with configurable maximum size protection, wrapping Echo v5's `DecompressWithConfig`.

## Customization Interfaces

- `DecompressSkipper` (`DecompressSkipper() middleware.Skipper`)
- `DecompressDecompressor` (`DecompressDecompressor() middleware.Decompressor`)
- `DecompressConfig` (`DecompressConfig(*middleware.DecompressConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        decompress:
          maxDecompressedSize: 104857600 # 100MB
```
