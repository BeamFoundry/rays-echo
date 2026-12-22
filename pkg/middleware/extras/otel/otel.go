// Package otel provides an embeddable OpenTelemetry middleware adapter for Rays Echo
// wrapping the official [github.com/labstack/echo-otel/v5] module.
package otel

import (
	"fmt"
	"slices"

	echootel "github.com/labstack/echo-otel/v5"
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	oteltrace "go.opentelemetry.io/otel/trace"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// OtelSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to indicate when to skip OpenTelemetry instrumentation.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelSkipper interface {
	OtelSkipper() echomw.Skipper
}

// OtelTracerProvider is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to override the [oteltrace.TracerProvider].
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelTracerProvider interface {
	OtelTracerProvider() oteltrace.TracerProvider
}

// OtelMeterProvider is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to override the [otelmetric.MeterProvider].
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelMeterProvider interface {
	OtelMeterProvider() otelmetric.MeterProvider
}

// OtelPropagators is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to override the [propagation.TextMapPropagator].
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelPropagators interface {
	OtelPropagators() propagation.TextMapPropagator
}

// OtelOnNextError is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to handle errors returned by downstream handlers.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelOnNextError interface {
	OtelOnNextError() echootel.OnErrorFunc
}

// OtelOnExtractionError is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to handle request extraction errors.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelOnExtractionError interface {
	OtelOnExtractionError() echootel.OnErrorFunc
}

// OtelSpanStartOptions is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to append [oteltrace.SpanStartOption] values to each started span.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelSpanStartOptions interface {
	OtelSpanStartOptions() []oteltrace.SpanStartOption
}

// OtelSpanStartAttributes is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to attach custom attributes when a server span starts.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelSpanStartAttributes interface {
	OtelSpanStartAttributes() echootel.AttributesFunc
}

// OtelSpanEndAttributes is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to attach custom attributes when a server span ends.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelSpanEndAttributes interface {
	OtelSpanEndAttributes() echootel.AttributesFunc
}

// OtelMetricAttributes is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to customize attributes attached to recorded metrics.
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelMetricAttributes interface {
	OtelMetricAttributes() echootel.MetricAttributesFunc
}

// OtelMetricsRecorder is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to supply a custom [echootel.MetricsRecorder].
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelMetricsRecorder interface {
	OtelMetricsRecorder() echootel.MetricsRecorder
}

// OtelConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Otel], to review and customize the [*echootel.Config].
//
// Please see the [echo-otel] documentation.
//
// [echo-otel]: https://github.com/labstack/echo-otel
type OtelConfig interface {
	OtelConfig(config *echootel.Config)
}

type otelConfigurationProperties struct {
	serverName            string
	capturedContextKeys   []string
	logMissingContextKeys bool
}

type otelConfig struct {
	otel otelConfigurationProperties
}

var _, _ = any(&EchoMwConfig[otelConfig]{}).(Stereotype)

func contextAttribute(key string, val any) attribute.KeyValue {
	if s, ok := val.(string); ok {
		return attribute.String("echo.context."+key, s)
	}
	return attribute.String("echo.context."+key, fmt.Sprint(val))
}

// [Otel] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping [github.com/labstack/echo-otel/v5].
//
// [Otel] implements [EchoPreTxHandler] so that it executes before [TransactionManager]
// context binding, ensuring trace spans propagate into transaction contexts.
//
// It automatically injects optional [oteltrace.TracerProvider], [otelmetric.MeterProvider],
// and [propagation.TextMapPropagator] Beams (such as those provided by rays-otel).
//
// # Example
//
//	type ApiPathFilter struct {
//		EchoPathFilter
//		Otel
//	}
//
//	func (this *ApiPathFilter) OtelConfig(config *echootel.Config) {
//		config.ServerName = "api.example.com"
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties, injected OpenTelemetry
// Beams, and optional interfaces implemented on the parent [EchoController] or
// [EchoPathFilter]: [OtelSkipper], [OtelTracerProvider], [OtelMeterProvider],
// [OtelPropagators], [OtelOnNextError], [OtelOnExtractionError], [OtelSpanStartOptions],
// [OtelSpanStartAttributes], [OtelSpanEndAttributes], [OtelMetricAttributes],
// [OtelMetricsRecorder], and [OtelConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					otel:
//						serverName: ""
//						capturedContextKeys:
//							- httpPolicy
//						logMissingContextKeys: false
//
// [echo-otel]: https://github.com/labstack/echo-otel
type Otel struct {
	config         *EchoMwConfig[otelConfig] `@:"Inject"`
	logger         Logging                   `@:"Inject"`
	cfg            *echootel.Config
	tracerProvider Optional[oteltrace.TracerProvider]      `@:"Inject"`
	meterProvider  Optional[otelmetric.MeterProvider]      `@:"Inject"`
	propagator     Optional[propagation.TextMapPropagator] `@:"Inject"`
}

var (
	_ EchoPreTxHandler       = &Otel{}
	_ InnerBeamPostConstruct = &Otel{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Otel) PostConstruct(parent any) Error {
	raw := this.config.GetConfig(parent)
	cfg := &echootel.Config{
		ServerName: raw.otel.serverName,
	}

	if tp, ok := this.tracerProvider.Get(); ok {
		cfg.TracerProvider = tp
	}
	if mp, ok := this.meterProvider.Get(); ok {
		cfg.MeterProvider = mp
	}
	if prop, ok := this.propagator.Get(); ok {
		cfg.Propagators = prop
	}

	if skipper, ok := parent.(OtelSkipper); ok {
		cfg.Skipper = skipper.OtelSkipper()
	}
	if tp, ok := parent.(OtelTracerProvider); ok {
		if provider := tp.OtelTracerProvider(); provider != nil {
			cfg.TracerProvider = provider
		}
	}
	if mp, ok := parent.(OtelMeterProvider); ok {
		if provider := mp.OtelMeterProvider(); provider != nil {
			cfg.MeterProvider = provider
		}
	}
	if prop, ok := parent.(OtelPropagators); ok {
		if propagators := prop.OtelPropagators(); propagators != nil {
			cfg.Propagators = propagators
		}
	}
	if onNext, ok := parent.(OtelOnNextError); ok {
		cfg.OnNextError = onNext.OtelOnNextError()
	}
	if onExtract, ok := parent.(OtelOnExtractionError); ok {
		cfg.OnExtractionError = onExtract.OtelOnExtractionError()
	}
	if startOpts, ok := parent.(OtelSpanStartOptions); ok {
		cfg.SpanStartOptions = startOpts.OtelSpanStartOptions()
	}
	if startAttrs, ok := parent.(OtelSpanStartAttributes); ok {
		cfg.SpanStartAttributes = startAttrs.OtelSpanStartAttributes()
	}

	var endAttrFns []echootel.AttributesFunc
	if keys := raw.otel.capturedContextKeys; len(keys) > 0 {
		captured := slices.Clone(keys)
		logMissing := raw.otel.logMissingContextKeys
		endAttrFns = append(endAttrFns, func(c *echo.Context, _ *echootel.Values, attrs []attribute.KeyValue) []attribute.KeyValue {
			for _, key := range captured {
				if val := c.Get(key); val != nil {
					attrs = append(attrs, contextAttribute(key, val))
				} else if logMissing {
					this.logger.Error("Captured echo.Context key not found", "key", key)
				}
			}
			return attrs
		})
	}
	if endAttrs, ok := parent.(OtelSpanEndAttributes); ok {
		if fn := endAttrs.OtelSpanEndAttributes(); fn != nil {
			endAttrFns = append(endAttrFns, fn)
		}
	}
	if len(endAttrFns) == 1 {
		cfg.SpanEndAttributes = endAttrFns[0]
	} else if len(endAttrFns) > 1 {
		cfg.SpanEndAttributes = func(c *echo.Context, v *echootel.Values, attrs []attribute.KeyValue) []attribute.KeyValue {
			for _, fn := range endAttrFns {
				attrs = fn(c, v, attrs)
			}
			return attrs
		}
	}

	if metricAttrs, ok := parent.(OtelMetricAttributes); ok {
		cfg.MetricAttributes = metricAttrs.OtelMetricAttributes()
	}
	if metricsRec, ok := parent.(OtelMetricsRecorder); ok {
		cfg.Metrics = metricsRec.OtelMetricsRecorder()
	}
	if customizer, ok := parent.(OtelConfig); ok {
		customizer.OtelConfig(cfg)
	}

	this.cfg = cfg
	return nil
}

// PreTxBinding implements [EchoPreTxHandler] so OpenTelemetry executes before
// transaction context binding.
func (this *Otel) PreTxBinding() {}

// Handler implements [EchoHandler].
func (this *Otel) Handler() echo.MiddlewareFunc {
	return echootel.NewMiddlewareWithConfig(*this.cfg)
}
