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

- Implements `EchoPreTxHandler` (`PreTxBinding()`), ensuring tracing spans start **before** `TransactionManager.SetContext` so downstream repositories inherit the active trace context.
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
