package middleware

import (
	"time"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// RateLimiterSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to indicate when to skip this middleware.
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterSkipper interface {
	RateLimiterSkipper() echomw.Skipper
}

// RateLimiterBeforeFunc is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to execute a callback before rate limit checking.
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterBeforeFunc interface {
	RateLimiterBeforeFunc() echomw.BeforeFunc
}

// RateLimiterIdentifierExtractor is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to customize how a client identifier is extracted from a request.
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterIdentifierExtractor interface {
	RateLimiterIdentifierExtractor() echomw.Extractor
}

// RateLimiterStore is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to supply a custom [echomw.RateLimiterStore].
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterStore interface {
	RateLimiterStore() echomw.RateLimiterStore
}

// RateLimiterErrorHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to customize error responses when identifier extraction fails.
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterErrorHandler interface {
	RateLimiterErrorHandler() func(c *echo.Context, err error) error
}

// RateLimiterDenyHandler is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to customize responses when a request is rate limited.
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterDenyHandler interface {
	RateLimiterDenyHandler() func(c *echo.Context, identifier string, err error) error
}

// RateLimiterConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [RateLimiter], to review and customize the [*echomw.RateLimiterConfig].
//
// Please see the [ratelimiter] middleware documentation.
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiterConfig interface {
	RateLimiterConfig(config *echomw.RateLimiterConfig)
}

type rateLimiterConfigurationProperties struct {
	rate      float64
	burst     int
	expiresIn time.Duration
}

type rateLimiterConfig struct {
	rateLimiter rateLimiterConfigurationProperties
}

var _, _ = any(&EchoMwConfig[rateLimiterConfig]{}).(Stereotype)

func (this *rateLimiterConfig) Config() echomw.RateLimiterConfig {
	config := echomw.DefaultRateLimiterConfig
	if this.rateLimiter.rate > 0 {
		memCfg := echomw.DefaultRateLimiterMemoryStoreConfig
		memCfg.Rate = this.rateLimiter.rate
		if this.rateLimiter.burst > 0 {
			memCfg.Burst = this.rateLimiter.burst
		}
		if this.rateLimiter.expiresIn > 0 {
			memCfg.ExpiresIn = this.rateLimiter.expiresIn
		}
		config.Store = echomw.NewRateLimiterMemoryStoreWithConfig(memCfg)
	}
	return config
}

// [RateLimiter] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], wrapping Echo v5's RateLimiter middleware.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		RateLimiter
//	}
//
//	func (this *ApiController) RateLimiterConfig(config *middleware.RateLimiterConfig) {
//		config.Store = middleware.NewRateLimiterMemoryStore(20)
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [RateLimiterSkipper], [RateLimiterBeforeFunc], [RateLimiterIdentifierExtractor],
// [RateLimiterStore], [RateLimiterErrorHandler], [RateLimiterDenyHandler], and
// [RateLimiterConfig].
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					rateLimiter:
//						rate: 10
//						burst: 30
//						expiresIn: 3m
//
// [ratelimiter]: https://echo.labstack.com/docs/middleware/rate-limiter
type RateLimiter struct {
	config *EchoMwConfig[rateLimiterConfig] `@:"Inject"`
	cfg    *echomw.RateLimiterConfig
}

var (
	_ EchoHandler            = &RateLimiter{}
	_ InnerBeamPostConstruct = &RateLimiter{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *RateLimiter) PostConstruct(parent any) Error {
	this.cfg = new(this.config.GetConfig(parent).Config())
	if skipper, ok := parent.(RateLimiterSkipper); ok {
		this.cfg.Skipper = skipper.RateLimiterSkipper()
	}
	if before, ok := parent.(RateLimiterBeforeFunc); ok {
		this.cfg.BeforeFunc = before.RateLimiterBeforeFunc()
	}
	if extractor, ok := parent.(RateLimiterIdentifierExtractor); ok {
		this.cfg.IdentifierExtractor = extractor.RateLimiterIdentifierExtractor()
	}
	if store, ok := parent.(RateLimiterStore); ok {
		this.cfg.Store = store.RateLimiterStore()
	}
	if errHandler, ok := parent.(RateLimiterErrorHandler); ok {
		this.cfg.ErrorHandler = errHandler.RateLimiterErrorHandler()
	}
	if denyHandler, ok := parent.(RateLimiterDenyHandler); ok {
		this.cfg.DenyHandler = denyHandler.RateLimiterDenyHandler()
	}
	if customizer, ok := parent.(RateLimiterConfig); ok {
		customizer.RateLimiterConfig(this.cfg)
	}
	if this.cfg.Store == nil {
		return NewError("InvalidRateLimiterConfig", "rateLimiter rate must be positive or a custom RateLimiterStore must be provided")
	}
	return nil
}

// Handler implements [EchoHandler].
func (this *RateLimiter) Handler() echo.MiddlewareFunc {
	return echomw.RateLimiterWithConfig(*this.cfg)
}
