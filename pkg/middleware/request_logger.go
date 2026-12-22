package middleware

import (
	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RequestLoggerSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestLogger], to indicate when to skip this middleware.
//
// Please see the [requestlogger] middleware documentation.
//
// [requestlogger]: https://echo.labstack.com/docs/middleware/logger
type RequestLoggerSkipper interface {
	RequestLoggerSkipper() echomw.Skipper
}

// RequestLoggerBeforeNextFunc is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestLogger], to run a callback before the next handler executes.
//
// Please see the [requestlogger] middleware documentation.
//
// [requestlogger]: https://echo.labstack.com/docs/middleware/logger
type RequestLoggerBeforeNextFunc interface {
	RequestLoggerBeforeNextFunc() func(c *echo.Context)
}

// RequestLoggerLogValuesFunc is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestLogger], to customize how extracted request/response values are logged.
//
// Please see the [requestlogger] middleware documentation.
//
// [requestlogger]: https://echo.labstack.com/docs/middleware/logger
type RequestLoggerLogValuesFunc interface {
	RequestLoggerLogValuesFunc() func(c *echo.Context, v echomw.RequestLoggerValues) error
}

// RequestLoggerConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RequestLogger], to review and customize the [*echomw.RequestLoggerConfig].
//
// Please see the [requestlogger] middleware documentation.
//
// [requestlogger]: https://echo.labstack.com/docs/middleware/logger
type RequestLoggerConfig interface {
	RequestLoggerConfig(config *echomw.RequestLoggerConfig)
}

type requestLoggerConfigurationProperties struct {
	logHeaders       []string
	logQueryParams   []string
	logFormValues    []string
	handleError      bool
	logLatency       bool
	logProtocol      bool
	logRemoteIP      bool
	logHost          bool
	logMethod        bool
	logURI           bool
	logURIPath       bool
	logRoutePath     bool
	logRequestID     bool
	logReferer       bool
	logUserAgent     bool
	logStatus        bool
	logContentLength bool
	logResponseSize  bool
}

type requestLoggerConfig struct {
	requestLogger requestLoggerConfigurationProperties
}

var _, _ = any(&EchoMwConfig[requestLoggerConfig]{}).(Stereotype)

func (this *requestLoggerConfig) Config() echomw.RequestLoggerConfig {
	p := &this.requestLogger
	return echomw.RequestLoggerConfig{
		HandleError:      p.handleError,
		LogLatency:       p.logLatency,
		LogProtocol:      p.logProtocol,
		LogRemoteIP:      p.logRemoteIP,
		LogHost:          p.logHost,
		LogMethod:        p.logMethod,
		LogURI:           p.logURI,
		LogURIPath:       p.logURIPath,
		LogRoutePath:     p.logRoutePath,
		LogRequestID:     p.logRequestID,
		LogReferer:       p.logReferer,
		LogUserAgent:     p.logUserAgent,
		LogStatus:        p.logStatus,
		LogContentLength: p.logContentLength,
		LogResponseSize:  p.logResponseSize,
		LogHeaders:       p.logHeaders,
		LogQueryParams:   p.logQueryParams,
		LogFormValues:    p.logFormValues,
	}
}

func defaultRequestLoggerFunc(cfg *echomw.RequestLoggerConfig, logger Logging) func(*echo.Context, echomw.RequestLoggerValues) error {
	return func(_ *echo.Context, v echomw.RequestLoggerValues) error {
		fields := []struct {
			val     any
			key     string
			enabled bool
		}{
			{v.Method, "method", cfg.LogMethod},
			{v.URI, "uri", cfg.LogURI},
			{v.URIPath, "uri_path", cfg.LogURIPath},
			{v.RoutePath, "route_path", cfg.LogRoutePath},
			{v.Status, "status", cfg.LogStatus},
			{v.Latency, "latency", cfg.LogLatency},
			{v.Protocol, "protocol", cfg.LogProtocol},
			{v.RemoteIP, "remote_ip", cfg.LogRemoteIP},
			{v.Host, "host", cfg.LogHost},
			{v.RequestID, "request_id", cfg.LogRequestID},
			{v.Referer, "referer", cfg.LogReferer},
			{v.UserAgent, "user_agent", cfg.LogUserAgent},
			{v.ContentLength, "content_length", cfg.LogContentLength},
			{v.ResponseSize, "response_size", cfg.LogResponseSize},
			{v.Headers, "headers", len(cfg.LogHeaders) > 0},
			{v.QueryParams, "query_params", len(cfg.LogQueryParams) > 0},
			{v.FormValues, "form_values", len(cfg.LogFormValues) > 0},
			{v.Error, "error", v.Error != nil},
		}
		attrs := make([]any, 0, len(fields)*2)
		for _, f := range fields {
			if f.enabled {
				attrs = append(attrs, f.key, f.val)
			}
		}
		logger.Info("HTTP request", attrs...)
		return nil
	}
}

// [RequestLogger] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's RequestLogger middleware.
//
// By default, it logs structured request entries via Rays' injected [Logging] service unless
// overridden by [RequestLoggerLogValuesFunc] or [RequestLoggerConfig].
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		RequestLogger
//	}
//
//	func (this *ApiController) RequestLoggerConfig(config *middleware.RequestLoggerConfig) {
//		config.LogLatency = true
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [RequestLoggerSkipper], [RequestLoggerBeforeNextFunc], [RequestLoggerLogValuesFunc],
// and [RequestLoggerConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					requestLogger:
//						handleError: false
//						logLatency: true
//						logProtocol: false
//						logRemoteIP: true
//						logHost: false
//						logMethod: true
//						logURI: true
//						logURIPath: false
//						logRoutePath: false
//						logRequestID: false
//						logReferer: false
//						logUserAgent: false
//						logStatus: true
//						logContentLength: false
//						logResponseSize: false
//						logHeaders: []
//						logQueryParams: []
//						logFormValues: []
//
// [requestlogger]: https://echo.labstack.com/docs/middleware/logger
type RequestLogger struct {
	config *EchoMwConfig[requestLoggerConfig] `@:"Inject"`
	logger Logging                            `@:"Inject"`
	cfg    *echomw.RequestLoggerConfig
}

var (
	_ EchoHandler            = &RequestLogger{}
	_ InnerBeamPostConstruct = &RequestLogger{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *RequestLogger) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RequestLoggerSkipper); ok {
		this.cfg.Skipper = skipper.RequestLoggerSkipper()
	}
	if before, ok := parent.(RequestLoggerBeforeNextFunc); ok {
		this.cfg.BeforeNextFunc = before.RequestLoggerBeforeNextFunc()
	}
	if logFn, ok := parent.(RequestLoggerLogValuesFunc); ok {
		this.cfg.LogValuesFunc = logFn.RequestLoggerLogValuesFunc()
	}
	if customizer, ok := parent.(RequestLoggerConfig); ok {
		customizer.RequestLoggerConfig(this.cfg)
	}
	if this.cfg.LogValuesFunc == nil {
		this.cfg.LogValuesFunc = defaultRequestLoggerFunc(this.cfg, this.logger)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *RequestLogger) Handler() echo.MiddlewareFunc {
	return echomw.RequestLoggerWithConfig(*this.cfg)
}
