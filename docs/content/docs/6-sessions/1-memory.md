---
title: "In-Memory Store"
weight: 1
---

# In-Memory Session Store (`memory`)

`memory.MemoryStore` is the default session store in `rays-echo`. It is a trimmed-down, concurrency-safe in-memory equivalent of Gorilla's `CookieStore` that requires **no encryption or signing keys**.

Cookies carry only a cryptographically random opaque session identifier (`crypto/rand.Text()`), while session values live in server memory with lazy expiration and periodic background garbage collection (`gcInterval`), stopped automatically on container `Shutdown()`.

## Default YAML Configuration

```yaml
rays:
  echo:
    sessions:
      primary: memory
      memory:
        primary:
          gcInterval: 10s
          path: "/"
          domain: ""
          maxAge: 1800
          secure: false
          httpOnly: true
          partitioned: false
          sameSite: "Lax"
```

## Programmatic Override (`memory.MemoryConfigOverride`)

```go
type CustomMemorySession struct {
	Component
}

var _, _ = any(&CustomMemorySession{}).(Stereotype)

func (this *CustomMemorySession) MemoryConfigOverride(instance string, cfg *memory.MemoryConfig) {
	cfg.GCInterval = 30 * time.Second
	cfg.Options.MaxAge = 3600
}
```
