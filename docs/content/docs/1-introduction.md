---
title: "Introduction & Architecture"
weight: 1
---

# Introduction & Architecture

**Rays Echo** brings the [Echo v5](https://echo.labstack.com/) web framework (`github.com/labstack/echo/v5`) into the **BeamFoundry Rays** Inversion of Control (IoC) ecosystem.

## Core Benefits

1. **Injected Controllers (`EchoController`)**: Define HTTP endpoints as methods on structs and inject repositories, services, configuration properties, and transaction managers via Rays `@:"Inject"` tags.
2. **Managed Server Lifecycle (`EchoStartConfig`)**: Echo v5's `StartConfig.Start(ctx, app)` startup and graceful shutdown are managed automatically by the Rays `ApplicationContext`.
3. **Declarative Routing & Middlewares**: Map route prefixes, HTTP methods, native Echo middlewares (`EchoHandler`), pre-routing middlewares (`EchoPreHandler`), pre-transaction middlewares (`EchoPreTxHandler`), and `net/http` middlewares (`EchoFilterHandler`) directly on structs.
4. **Controller-Level Error Handling (`EchoErrorHandler`)**: Scope custom `echo.HTTPErrorHandler` logic per controller with deterministic 3-tier fallback.
5. **Multi-Server & Multi-Framework Isolation (`EchoServer`)**: Run multiple Echo servers or coexist cleanly with `rays-fiber` in the same binary via the derived `EchoServer` attribute and conditional `SecurityEngine`.
6. **Turnkey Sessions, Templates, Validation & Security**: Configurable Gorilla session drivers, Go `html/template` rendering, `rays/pkg/i18n` validation, OpenTelemetry tracing, and full `rays-web-security` integration.
