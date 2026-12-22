module github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel

go 1.27.2

require (
	github.com/BeamFoundry/rays v0.6.0-rc.2
	github.com/BeamFoundry/rays-echo v0.0.0-20261208091942-a7b891c70eba // x-release-please-version
	github.com/labstack/echo-otel/v5 v5.0.0
	github.com/labstack/echo/v5 v5.5.0
	github.com/onsi/ginkgo/v2 v2.39.1
	github.com/onsi/gomega v1.47.1
	go.opentelemetry.io/otel v1.47.0
	go.opentelemetry.io/otel/metric v1.47.0
	go.opentelemetry.io/otel/sdk v1.47.0
	go.opentelemetry.io/otel/sdk/metric v1.47.0
	go.opentelemetry.io/otel/trace v1.47.0
)
