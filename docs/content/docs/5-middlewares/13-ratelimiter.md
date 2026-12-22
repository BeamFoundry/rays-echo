---
title: "RateLimiter"
weight: 13
---

# RateLimiter

Request rate limiting middleware wrapping Echo v5's `RateLimiterWithConfig` (with a default in-memory `RateLimiterMemoryStore`).

## Customization Interfaces

- `RateLimiterSkipper` (`RateLimiterSkipper() middleware.Skipper`)
- `RateLimiterBeforeFunc` (`RateLimiterBeforeFunc() middleware.BeforeFunc`)
- `RateLimiterIdentifierExtractor` (`RateLimiterIdentifierExtractor() middleware.Extractor`)
- `RateLimiterStore` (`RateLimiterStore() middleware.RateLimiterStore`)
- `RateLimiterErrorHandler` (`RateLimiterErrorHandler() func(*echo.Context, error) error`)
- `RateLimiterDenyHandler` (`RateLimiterDenyHandler() func(*echo.Context, string, error) error`)
- `RateLimiterConfig` (`RateLimiterConfig(*middleware.RateLimiterConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        rateLimiter:
          rate: 10
          burst: 30
          expiresIn: 3m
```
