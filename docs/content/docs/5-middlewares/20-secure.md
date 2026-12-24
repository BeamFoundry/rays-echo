---
title: "Secure"
weight: 20
---

# Secure

Sets HTTP security headers (XSS protection, nosniff, X-Frame-Options, HSTS, CSP, Referrer-Policy), wrapping Echo v5's `SecureWithConfig`.

## Customization Interfaces

- `SecureSkipper` (`SecureSkipper() middleware.Skipper`)
- `SecureConfig` (`SecureConfig(*middleware.SecureConfig)`)

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        secure:
          xssProtection: "1; mode=block"
          contentTypeNosniff: "nosniff"
          xFrameOptions: "SAMEORIGIN"
          hstsMaxAge: 0
          hstsExcludeSubdomains: false
          contentSecurityPolicy: ""
          cspReportOnly: false
          hstsPreloadEnabled: false
          referrerPolicy: ""
```
