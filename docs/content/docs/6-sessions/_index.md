---
title: "Session Store Drivers"
weight: 6
bookCollapseSection: false
---

# Session Store Drivers (`pkg/sessions`)

`rays-echo` manages HTTP sessions via `github.com/gorilla/sessions` (`v1.4.0`), selecting drivers declaratively from YAML through `SessionStoreProvider` and `SessionStoreEngine`.

> **Multi-server warning:** By default, all Echo servers share the configured primary session store and `"sessionid"` cookie name, which intentionally allows a single authenticated session to span multiple listeners. If you run multiple Echo servers with distinct `HttpSecurity` realms and want isolated authentication per server, configure a dedicated named store instance (for example, `store: "memory:admin"`) and/or a distinct `cookieName` on each server. For Gorilla's `cookie:<name>` and `filesystem:<name>` drivers, unconfigured named instances inherit `"primary"`'s keys (and directory `path` for `filesystem`), so define distinct `keyPairs` (and `path` for `filesystem`) or distinct `cookieName` values per realm.

## Driver Selection

```yaml
rays:
  echo:
    sessions:
      primary: memory # memory | cookie | filesystem
    servers:
      primary:
        session:
          store: null # null / "default" uses rays.echo.sessions.primary, or "<driver>:<instance>"
```

## Built-In Drivers

- [In-Memory Store (`memory`)](/rays-echo/docs/6-sessions/1-memory/) — default, no encryption keys required.
- [Gorilla Cookie Store (`cookie`)](/rays-echo/docs/6-sessions/2-cookie/) — signed/encrypted client-side cookies.
- [Gorilla Filesystem Store (`filesystem`)](/rays-echo/docs/6-sessions/3-filesystem/) — server-side session files.

## Writing Custom Third-Party Drivers

Implement `core.SessionStoreEngine` (`Store(instance string) (sessions.Store, Error)`) and register it via a `Configuration` Beam annotated with `Qualifier` (`Name:"<driver>"`), plus an optional default `sessions.Store` method guarded by `ConditionalOnProperty` (`Name:"rays.echo.sessions.primary" HavingValue:"<driver>"`).
