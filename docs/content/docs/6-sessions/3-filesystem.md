---
title: "Gorilla Filesystem Store"
weight: 3
---

# Gorilla Filesystem Store (`filesystem`)

Wraps `github.com/gorilla/sessions.NewFilesystemStore` to persist session payloads on the local filesystem.

> **Multi-server note:** Unconfigured named instances (such as `filesystem:admin`) inherit `primary`'s `path` directory and `keyPairs`. Configure a distinct `path` and `keyPairs` (and/or distinct `cookieName` values) under `rays.echo.sessions.filesystem.<name>` when isolating authentication realms across servers.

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
          keyPairs: []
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
	cfg.Path = "/var/tmp/sessions"
	cfg.MaxLength = 8192
}
```
