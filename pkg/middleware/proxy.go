package middleware

import (
	"maps"
	"net/http"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// ProxySkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to indicate when to skip this middleware.
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxySkipper interface {
	ProxySkipper() echomw.Skipper
}

// ProxyBalancer is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to supply the required [echomw.ProxyBalancer].
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyBalancer interface {
	ProxyBalancer() echomw.ProxyBalancer
}

// ProxyTransport is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to supply a custom [http.RoundTripper] transport.
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyTransport interface {
	ProxyTransport() http.RoundTripper
}

// ProxyModifyResponse is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to inspect or modify responses from upstream targets.
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyModifyResponse interface {
	ProxyModifyResponse() func(*http.Response) error
}

// ProxyRetryFilter is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to decide whether a failed upstream request should be retried.
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyRetryFilter interface {
	ProxyRetryFilter() func(c *echo.Context, e error) bool
}

// ProxyErrorHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to customize errors returned when proxying fails.
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyErrorHandler interface {
	ProxyErrorHandler() func(c *echo.Context, err error) error
}

// ProxyConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Proxy], to review and customize the [*echomw.ProxyConfig].
//
// Please see the [proxy] middleware documentation.
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type ProxyConfig interface {
	ProxyConfig(config *echomw.ProxyConfig)
}

type proxyConfigurationProperties struct {
	rewrite    map[string]string
	contextKey string
	retryCount int
}

type proxyConfig struct {
	proxy proxyConfigurationProperties
}

var _, _ = any(&EchoMwConfig[proxyConfig]{}).(Stereotype)

func (this *proxyConfig) Config() echomw.ProxyConfig {
	config := echomw.DefaultProxyConfig
	config.RetryCount = this.proxy.retryCount
	config.Rewrite = maps.Clone(this.proxy.rewrite)
	if this.proxy.contextKey != "" {
		config.ContextKey = this.proxy.contextKey
	}
	return config
}

// [Proxy] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's reverse Proxy middleware.
//
// # Example
//
//	type GatewayFilter struct {
//		EchoPathFilter
//		RequestMapping `Path:"/proxy"`
//		Proxy
//	}
//
//	func (this *GatewayFilter) ProxyBalancer() middleware.ProxyBalancer {
//		targetURL, _ := url.Parse("http://localhost:8080")
//		return middleware.NewRoundRobinBalancer([]*middleware.ProxyTarget{{URL: targetURL}})
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [ProxySkipper], [ProxyBalancer], [ProxyTransport], [ProxyModifyResponse], [ProxyRetryFilter],
// [ProxyErrorHandler], and [ProxyConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					proxy:
//						retryCount: 0
//						rewrite: {}
//						contextKey: "target"
//
// [proxy]: https://echo.labstack.com/docs/middleware/proxy
type Proxy struct {
	config *EchoMwConfig[proxyConfig] `@:"Inject"`
	cfg    *echomw.ProxyConfig
}

var (
	_ EchoHandler             = &Proxy{}
	_ EchoPostSecurityHandler = &Proxy{}
	_ InnerBeamPostConstruct  = &Proxy{}
)

// PostSecurity implements [EchoPostSecurityHandler].
func (*Proxy) PostSecurity() {}

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Proxy) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(ProxySkipper); ok {
		this.cfg.Skipper = skipper.ProxySkipper()
	}
	if balancer, ok := parent.(ProxyBalancer); ok {
		this.cfg.Balancer = balancer.ProxyBalancer()
	}
	if transport, ok := parent.(ProxyTransport); ok {
		this.cfg.Transport = transport.ProxyTransport()
	}
	if modify, ok := parent.(ProxyModifyResponse); ok {
		//nolint:bodyclose // Returns callback function; Echo proxy middleware manages response body lifecycle.
		this.cfg.ModifyResponse = modify.ProxyModifyResponse()
	}
	if retryFilter, ok := parent.(ProxyRetryFilter); ok {
		this.cfg.RetryFilter = retryFilter.ProxyRetryFilter()
	}
	if errHandler, ok := parent.(ProxyErrorHandler); ok {
		this.cfg.ErrorHandler = errHandler.ProxyErrorHandler()
	}
	if customizer, ok := parent.(ProxyConfig); ok {
		customizer.ProxyConfig(this.cfg)
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *Proxy) Handler() echo.MiddlewareFunc {
	return echomw.ProxyWithConfig(*this.cfg)
}
