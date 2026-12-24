---
title: "OpenTelemetry (Otel)"
weight: 1
---

# OpenTelemetry Middleware (`pkg/middleware/extras/otel`)

Wraps the official [github.com/labstack/echo-otel/v5](https://github.com/labstack/echo-otel) middleware as a separate Go sub-module.

## Installation

```bash
go get github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel
```

## Features

- Implements `EchoPreTxHandler` (`PreTxBinding()`): when embedded on a global `EchoPathFilter`, tracing spans start before both the server's global `TransactionManager.SetContext` binding and `SecurityFilterChain`; when embedded on an `EchoController` alongside `HttpSecurity` and `TransactionManager`, the server still binds `TransactionManager` globally before security (without the controller's span), and the controller re-binds `TransactionManager.SetContext` with the active span so downstream services and repositories inherit the trace context.
- Automatically injects optional `oteltrace.TracerProvider`, `otelmetric.MeterProvider`, and `propagation.TextMapPropagator` Beams (compatible with `rays-otel`).
- Captures configured Echo context keys (default: `["httpPolicy"]`) onto server spans as `echo.context.<key>` attributes.

## Default YAML Configuration

```yaml
rays:
  echo:
    servers:
      primary:
        otel:
          serverName: ""
          capturedContextKeys:
            - httpPolicy
          logMissingContextKeys: false
```

## Customization Interfaces

`OtelSkipper`, `OtelTracerProvider`, `OtelMeterProvider`, `OtelPropagators`, `OtelOnNextError`, `OtelOnExtractionError`, `OtelSpanStartOptions`, `OtelSpanStartAttributes`, `OtelSpanEndAttributes`, `OtelMetricAttributes`, `OtelMetricsRecorder`, and `OtelConfig(*echootel.Config)`.
