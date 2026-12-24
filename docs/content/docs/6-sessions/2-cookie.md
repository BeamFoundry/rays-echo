---
title: "Gorilla Cookie Store"
weight: 2
---

# Gorilla Cookie Store (`cookie`)

Wraps `github.com/gorilla/sessions.NewCookieStore` for signed and optionally encrypted client-side session cookies.

> **Security note:** `CookieStore` is stateless — session state lives entirely inside the client cookie. Logging out expires the browser's cookie, but a previously copied cookie remains valid until its `maxAge` expires or the validating key is rotated. Use a server-side store (`memory` or `filesystem`) when immediate server-side logout revocation is required.
>
> When isolating multiple servers with named instances (such as `cookie:admin`), define distinct `keyPairs` (and/or distinct `cookieName` values) under `rays.echo.sessions.cookie.<name>` — unconfigured named instances inherit `primary`'s `keyPairs`.

> **Required key:** Before selecting the `cookie` driver, configure at least one secret authentication key in `keyPairs` (for example via YAML/environment substitution or `CookieStoreConfigOverride`). Leaving `keyPairs` empty creates no Gorilla codecs and causes session saving to fail.

## Default YAML Configuration

```yaml
rays:
  echo:
    sessions:
      primary: cookie
      cookie:
        primary:
          # Required: supply at least one secret authentication key (plus optional 16/24/32-byte encryption key)
          keyPairs:
            - "${SESSION_AUTH_KEY}"
          path: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
```

## Programmatic Override (`gorilla.CookieStoreConfigOverride`)

```go
type CustomCookieSession struct {
	Component
}

var _, _ = any(&CustomCookieSession{}).(Stereotype)

func (this *CustomCookieSession) CookieStoreConfigOverride(instance string, cfg *gorilla.CookieStoreConfig) {
	cfg.KeyPairs = [][]byte{[]byte("32-byte-auth-key-0123456789abcde")}
	cfg.Options.Secure = true
}
```
