package otel_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"

	echootel "github.com/labstack/echo-otel/v5"
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"
	"go.opentelemetry.io/otel/attribute"
	otelmetric "go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	oteltrace "go.opentelemetry.io/otel/trace"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var (
	testTracerProvider oteltrace.TracerProvider
	testMeterProvider  otelmetric.MeterProvider
	testPropagator     propagation.TextMapPropagator
	testMetricsRec     *customMetricsRecorder
)

type otelProviderConfig struct {
	Configuration
}

func (this *otelProviderConfig) TracerProvider() oteltrace.TracerProvider {
	return testTracerProvider
}

func (this *otelProviderConfig) MeterProvider() otelmetric.MeterProvider {
	return testMeterProvider
}

func (this *otelProviderConfig) Propagator() propagation.TextMapPropagator {
	return testPropagator
}

type otelSimpleParent struct {
	Component
	Otel
}

type customMetricsRecorder struct {
	recorded int
}

//nolint:gocritic // Signature required by echootel.MetricsRecorder interface.
func (r *customMetricsRecorder) Record(_ *echo.Context, _ echootel.RecordValues) {
	r.recorded++
}

type otelFullParent struct {
	Component
	Otel
	nextErrCalled   bool
	extractErrSeen  bool
	startAttrCalled bool
	endAttrCalled   bool
	metricAttrSeen  bool
}

func (this *otelFullParent) OtelSkipper() echomw.Skipper {
	return func(c *echo.Context) bool { return c.Request().URL.Path == "/skip" }
}

func (this *otelFullParent) OtelTracerProvider() oteltrace.TracerProvider {
	return testTracerProvider
}

func (this *otelFullParent) OtelMeterProvider() otelmetric.MeterProvider {
	return testMeterProvider
}

func (this *otelFullParent) OtelPropagators() propagation.TextMapPropagator {
	return testPropagator
}

func (this *otelFullParent) OtelOnNextError() echootel.OnErrorFunc {
	return func(_ *echo.Context, _ error) { this.nextErrCalled = true }
}

func (this *otelFullParent) OtelOnExtractionError() echootel.OnErrorFunc {
	return func(_ *echo.Context, _ error) { this.extractErrSeen = true }
}

func (this *otelFullParent) OtelSpanStartOptions() []oteltrace.SpanStartOption {
	return []oteltrace.SpanStartOption{oteltrace.WithAttributes(attribute.String("start.opt", "yes"))}
}

func (this *otelFullParent) OtelSpanStartAttributes() echootel.AttributesFunc {
	return func(_ *echo.Context, _ *echootel.Values, attrs []attribute.KeyValue) []attribute.KeyValue {
		this.startAttrCalled = true
		return append(attrs, attribute.String("custom.start", "1"))
	}
}

func (this *otelFullParent) OtelSpanEndAttributes() echootel.AttributesFunc {
	return func(_ *echo.Context, _ *echootel.Values, attrs []attribute.KeyValue) []attribute.KeyValue {
		this.endAttrCalled = true
		return append(attrs, attribute.String("custom.end", "2"))
	}
}

func (this *otelFullParent) OtelMetricAttributes() echootel.MetricAttributesFunc {
	return func(_ *echo.Context, _ *echootel.Values) []attribute.KeyValue {
		this.metricAttrSeen = true
		return []attribute.KeyValue{attribute.String("metric.custom", "yes")}
	}
}

func (this *otelFullParent) OtelMetricsRecorder() echootel.MetricsRecorder {
	return testMetricsRec
}

func (this *otelFullParent) OtelConfig(cfg *echootel.Config) {
	cfg.ServerName = "api.example.com:8443"
}

var _ = Describe("OpenTelemetry Echo Middleware", func() {
	It("records spans and captured context keys using injected OTel providers", func() {
		recorder := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
		defer func() { Expect(tp.Shutdown(context.Background())).NotTo(HaveOccurred()) }()

		reader := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
		defer func() { Expect(mp.Shutdown(context.Background())).NotTo(HaveOccurred()) }()

		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"otel": map[string]any{
						"serverName":            "primary.example.com",
						"capturedContextKeys":   []any{"httpPolicy", "count", "missingKey"},
						"logMissingContextKeys": true,
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		testTracerProvider = tp
		testMeterProvider = mp
		testPropagator = &propagation.TraceContext{}
		AddBeamFor(&otelProviderConfig{})
		AddBeamFor(&otelSimpleParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*otelSimpleParent]()
		parent.PreTxBinding()

		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/items/:id", func(c *echo.Context) error {
			c.Set("httpPolicy", "authenticated")
			c.Set("count", 7)
			return c.String(http.StatusOK, "ok")
		})

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items/123", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))

		spans := recorder.Ended()
		Expect(spans).To(HaveLen(1))
		attrs := map[string]string{}
		for _, a := range spans[0].Attributes() {
			attrs[string(a.Key)] = a.Value.String()
		}
		Expect(attrs["echo.context.httpPolicy"]).To(Equal("authenticated"))
		Expect(attrs["echo.context.count"]).To(Equal("7"))
		Expect(attrs).NotTo(HaveKey("echo.context.missingKey"))
	})

	It("supports all parent override interfaces and chains SpanEndAttributes", func() {
		recorder := tracetest.NewSpanRecorder()
		tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
		defer func() { Expect(tp.Shutdown(context.Background())).NotTo(HaveOccurred()) }()

		reader := sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
		defer func() { Expect(mp.Shutdown(context.Background())).NotTo(HaveOccurred()) }()

		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"otel": map[string]any{
						"serverName":            "",
						"capturedContextKeys":   []any{"httpPolicy"},
						"logMissingContextKeys": false,
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		metricsRec := &customMetricsRecorder{}
		testTracerProvider = tp
		testMeterProvider = mp
		testPropagator = &propagation.TraceContext{}
		testMetricsRec = metricsRec
		AddBeamFor(&otelFullParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*otelFullParent]()
		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/err", func(c *echo.Context) error {
			c.Set("httpPolicy", "permitAll")
			return errors.New("handler boom")
		})
		e.GET("/skip", func(c *echo.Context) error {
			return c.NoContent(http.StatusOK)
		})

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/err", http.NoBody))
		Expect(parent.nextErrCalled).To(BeTrue())
		Expect(parent.startAttrCalled).To(BeTrue())
		Expect(parent.endAttrCalled).To(BeTrue())
		Expect(parent.metricAttrSeen).To(BeTrue())
		Expect(metricsRec.recorded).To(Equal(1))

		spans := recorder.Ended()
		Expect(spans).To(HaveLen(1))
		attrs := map[string]string{}
		for _, a := range spans[0].Attributes() {
			attrs[string(a.Key)] = a.Value.String()
		}
		Expect(attrs["echo.context.httpPolicy"]).To(Equal("permitAll"))
		Expect(attrs["custom.start"]).To(Equal("1"))
		Expect(attrs["custom.end"]).To(Equal("2"))
		Expect(attrs["start.opt"]).To(Equal("yes"))

		// Skipped request does not create a span.
		recSkip := httptest.NewRecorder()
		e.ServeHTTP(recSkip, httptest.NewRequest(http.MethodGet, "/skip", http.NoBody))
		Expect(recorder.Ended()).To(HaveLen(1))
	})
})
