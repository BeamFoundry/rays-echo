---
title: "Gorilla Filesystem Store"
weight: 3
---

# Gorilla Filesystem Store (`filesystem`)

Wraps `github.com/gorilla/sessions.NewFilesystemStore` to persist session payloads on the local filesystem.

> **Multi-server note:** Unconfigured named instances (such as `filesystem:admin`) inherit `primary`'s `path` directory and `keyPairs`. Configure a distinct `path` and `keyPairs` (and/or distinct `cookieName` values) under `rays.echo.sessions.filesystem.<name>` when isolating authentication realms across servers.

> **Required key & `maxAge`:** Before selecting the `filesystem` driver, supply a unique, randomly generated secret authentication key (Gorilla uses it to authenticate both cookies and stored session files). Leaving `keyPairs` empty creates no Gorilla codecs and causes session saving to fail. `maxAge` must also be positive (`> 0`), because Gorilla treats nonpositive `MaxAge` values on `FilesystemStore` as session deletion.
>
> **Do not hardcode keys or use `${ENV_VAR}` placeholders in YAML:** Rays' default YAML loader does not expand environment variable placeholders (a string like `"${SESSION_AUTH_KEY}"` would be used literally as a public signing key). Load secrets from the environment or a secret manager via `gorilla.FilesystemStoreConfigOverride` as shown below, and fail startup if the secret is missing.

## Default YAML Configuration

```yaml
rays:
  echo:
    sessions:
      primary: filesystem
      filesystem:
        primary:
          path: "" # empty uses os.TempDir()
          maxLength: 4096
          keyPairs: [] # supply secret keys via FilesystemStoreConfigOverride (never commit keys to YAML)
          cookiePath: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
```

## Programmatic Override (`gorilla.FilesystemStoreConfigOverride`)

```go
type CustomFilesystemSession struct {
	Component
}

var _, _ = any(&CustomFilesystemSession{}).(Stereotype)

func (this *CustomFilesystemSession) FilesystemStoreConfigOverride(instance string, cfg *gorilla.FilesystemStoreConfig) {
	authKey := os.Getenv("SESSION_AUTH_KEY")
	if len(authKey) < 32 {
		panic("SESSION_AUTH_KEY must be set to at least 32 bytes")
	}
	cfg.Path = "/var/tmp/sessions"
	cfg.MaxLength = 8192
	cfg.KeyPairs = [][]byte{[]byte(authKey)}
}
```
