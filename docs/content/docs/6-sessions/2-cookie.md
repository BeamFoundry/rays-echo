---
title: "Gorilla Cookie Store"
weight: 2
---

# Gorilla Cookie Store (`cookie`)

Wraps `github.com/gorilla/sessions.NewCookieStore` for signed and optionally encrypted client-side session cookies.

> **Security note:** `CookieStore` is stateless — session state lives entirely inside the client cookie. Logging out expires the browser's cookie, but a previously copied cookie remains valid until its `maxAge` expires or the validating key is rotated. Use a server-side store (`memory` or `filesystem`) when immediate server-side logout revocation is required.
>
> When isolating multiple servers with named instances (such as `cookie:admin`), define distinct `keyPairs` (and/or distinct `cookieName` values) under `rays.echo.sessions.cookie.<name>` — unconfigured named instances inherit `primary`'s `keyPairs`.

> **Required key:** Before selecting the `cookie` driver, supply a unique, randomly generated secret authentication key (and optional 16/24/32-byte encryption key). Leaving `keyPairs` empty creates no Gorilla codecs and causes session saving to fail.
>
> **Do not hardcode keys or use `${ENV_VAR}` placeholders in YAML:** Rays' default YAML loader does not expand environment variable placeholders (a string like `"${SESSION_AUTH_KEY}"` would be used literally as a public signing key). Load secrets from the environment or a secret manager via `gorilla.CookieStoreConfigOverride` as shown below, and fail startup if the secret is missing.

## Default YAML Configuration

```yaml
rays:
  echo:
    sessions:
      primary: cookie
      cookie:
        primary:
          keyPairs: [] # supply secret keys via CookieStoreConfigOverride (never commit keys to YAML)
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
	authKey := os.Getenv("SESSION_AUTH_KEY")
	if len(authKey) < 32 {
		panic("SESSION_AUTH_KEY must be set to at least 32 bytes")
	}
	cfg.KeyPairs = [][]byte{[]byte(authKey)}
	cfg.Options.Secure = true
}
```
