package controllers

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/internal/security"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/web"
)

// DefaultEchoAppProvider manages the lifecycle of [*echo.Echo] instances per server name,
// registering [EchoPathFilter]s, transaction context binding, and rays-web-security chains.
//
//nolint:govet // Embedded stereotype & injected field grouping follows Rays conventions.
type DefaultEchoAppProvider struct {
	Application
	appsConfig          *EchoAppServerConfig        `@:"Inject"`
	filters             map[string][]EchoPathFilter `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	logger              Logging                     `@:"Inject"`
	echoHttpSecurity    map[string][]*HttpSecurity  `@:"Inject{GroupBy=EchoServer}"`
	apps                map[string]*echo.Echo
	globalTxBound       map[string]bool
	serverHasSecurity   map[string]bool
	cancels             []context.CancelFunc
	securityMiddlewares Foundry[*EchoSecurityAppHandler] `@:"Inject"`
	securityFilterChain Optional[SecurityFilterChain]    `@:"Inject"`
	txManager           Optional[TransactionManager]     `@:"Inject"`
	lock                sync.Mutex
}

var (
	_    EchoAppProvider = &DefaultEchoAppProvider{}
	_    BeamRunner      = &DefaultEchoAppProvider{}
	_    BeamShutdown    = &DefaultEchoAppProvider{}
	_, _                 = any(&DefaultEchoAppProvider{}).(Stereotype)
)

// HasApp reports whether an Echo server has been initialized for the given server name.
func (this *DefaultEchoAppProvider) HasApp(name string) bool {
	this.lock.Lock()
	defer this.lock.Unlock()
	_, ok := this.apps[name]
	return ok
}

func (this *DefaultEchoAppProvider) resolveServerName(controllerType reflect.Type) (string, Error) {
	server := defaultServerName
	if controllerType != nil {
		vals, err := DefaultTypeCache.ParseForInterface[Server](controllerType)
		if err != nil {
			return "", err
		}
		if name := vals.GetOrDefault("Name", ""); name != "" {
			server = name
		}
	}
	return server, nil
}

func (this *DefaultEchoAppProvider) hasGlobalTxBinding(server string) bool {
	this.lock.Lock()
	defer this.lock.Unlock()
	return this.globalTxBound[server]
}

func (this *DefaultEchoAppProvider) hasSecurityFor(server string) bool {
	this.lock.Lock()
	defer this.lock.Unlock()
	return this.serverHasSecurity[server]
}

func (this *DefaultEchoAppProvider) provide(name string) (*echo.Echo, Error) {
	this.lock.Lock()
	defer this.lock.Unlock()
	if app, ok := this.apps[name]; ok {
		return app, nil
	}
	if !this.appsConfig.Exists(name) {
		return nil, NewError("InvalidServerName", fmt.Sprintf("Server configuration name %s not defined", name))
	}
	config := this.appsConfig.Config(name)
	app := echo.NewWithConfig(config)
	if err := this.customize(name, app); err != nil {
		return nil, err
	}
	this.apps[name] = app
	this.logger.Debug("AppProvider adding a new Echo app", "name", name)
	return app, nil
}

func (this *DefaultEchoAppProvider) provideFor(controllerType reflect.Type) (*echo.Echo, string, Error) {
	server, err := this.resolveServerName(controllerType)
	if err != nil {
		return nil, "", err
	}
	app, err := this.provide(server)
	return app, server, err
}

// Provide implements [EchoAppProvider].
func (this *DefaultEchoAppProvider) Provide(controllerType reflect.Type) (*echo.Echo, Error) {
	app, _, err := this.provideFor(controllerType)
	return app, err
}

type embeddedMiddleware struct {
	fieldType    reflect.Type
	handler      echo.MiddlewareFunc
	preRoute     bool
	preTx        bool
	postSecurity bool
}

func isSecurityEventFilter(mw embeddedMiddleware) bool {
	return FindFieldForInterface[SecurityEventFilter](mw.fieldType) != nil
}

func collectInstanceMiddlewares(instance reflect.Value) []embeddedMiddleware {
	result := []embeddedMiddleware{}
	value := instance
	annotatedType := instance.Type()
	if annotatedType.Kind() == reflect.Pointer {
		value = value.Elem()
		annotatedType = annotatedType.Elem()
	}
	for i := range annotatedType.NumField() {
		field := annotatedType.Field(i)
		if !field.Anonymous || field.Type.Kind() != reflect.Struct {
			continue
		}
		ptr := UnprotectValue(value.Field(i)).Addr().Interface()
		if mw, ok := ptr.(EchoHandler); ok {
			if h := mw.Handler(); h != nil {
				_, isPre := ptr.(EchoPreHandler)
				_, isPreTx := ptr.(EchoPreTxHandler)
				_, isPostSec := ptr.(EchoPostSecurityHandler)
				result = append(result, embeddedMiddleware{
					fieldType:    field.Type,
					handler:      h,
					preRoute:     isPre,
					preTx:        isPreTx,
					postSecurity: isPostSec,
				})
			}
			continue
		}
		if filter, ok := ptr.(EchoFilterHandler); ok {
			result = append(result, embeddedMiddleware{
				fieldType: field.Type,
				handler:   echo.WrapMiddleware(filter.Filter),
			})
		}
	}
	return result
}

func wrapScopedMiddlewares(path, method string, mws []echo.MiddlewareFunc) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		chain := next
		for _, mw := range slices.Backward(mws) {
			chain = mw(chain)
		}
		return func(c *echo.Context) error {
			if !matchPathPrefix(c.Request().URL.Path, path) {
				return next(c)
			}
			if method != "" && method != "ALL" && c.Request().Method != method {
				return next(c)
			}
			return chain(c)
		}
	}
}

func (this *DefaultEchoAppProvider) customize(name string, app *echo.Echo) Error {
	securityServerName := EchoServerPrefix + "." + name
	chain, hasChain := this.securityFilterChain.Get()
	var hasSecurity bool
	if hasChain {
		var err Error
		hasSecurity, err = chain.HasHttpSecurity(securityServerName)
		if err != nil {
			return err
		}
	}
	this.serverHasSecurity[name] = hasSecurity

	var deferredPostSecurity []echo.MiddlewareFunc
	if pathFilters, ok := this.filters[name]; ok {
		for _, pathFilter := range pathFilters {
			var path, method string
			mappingMethod := RequestMappingMethod{}.New().GET
			reflectType := reflect.TypeOf(pathFilter)
			if field := FindFieldWithAnnotation[RequestMapping](reflectType.Elem()); field != nil {
				if p, ok := field.Tag.Lookup("Path"); ok && p != "" {
					path = p
					if m, ok := field.Tag.Lookup("Method"); ok && m != "" {
						if err := mappingMethod.From(m); err != nil {
							this.logger.Error("IllegalArgumentException", fmt.Sprintf("Method %s is invalid", m))
							continue
						}
						method = mappingMethod.Name()
					}
				}
			}

			mws := collectInstanceMiddlewares(reflect.ValueOf(pathFilter))
			if hasSecurity {
				mws = slices.DeleteFunc(mws, isSecurityEventFilter)
			}
			if len(mws) == 0 {
				continue
			}

			if path == "" {
				for _, mw := range mws {
					switch {
					case mw.preRoute:
						app.Pre(mw.handler)
					case mw.postSecurity:
						deferredPostSecurity = append(deferredPostSecurity, mw.handler)
					default:
						app.Use(mw.handler)
					}
				}
				continue
			}

			var preMws, postMws, postSecMws []echo.MiddlewareFunc
			for _, mw := range mws {
				switch {
				case mw.preRoute:
					preMws = append(preMws, mw.handler)
				case mw.postSecurity:
					postSecMws = append(postSecMws, mw.handler)
				default:
					postMws = append(postMws, mw.handler)
				}
			}
			if len(preMws) > 0 {
				app.Pre(wrapScopedMiddlewares(path, method, preMws))
			}
			if len(postMws) > 0 {
				app.Use(wrapScopedMiddlewares(path, method, postMws))
			}
			if len(postSecMws) > 0 {
				deferredPostSecurity = append(deferredPostSecurity, wrapScopedMiddlewares(path, method, postSecMws))
			}
		}
	}

	if hasSecurity {
		if txMgr, ok := this.txManager.Get(); ok {
			app.Use(bindTxContextHandler(txMgr))
			this.globalTxBound[name] = true
		}
		ctx := context.Background()
		ctx = context.WithValue(ctx, PrototypeContextProxyType, app)
		ctx = context.WithValue(ctx, PrototypeContextProxyInstance, name)
		mdw, err := this.securityMiddlewares.Forge(ctx)
		if err != nil {
			return err
		}
		this.logger.Debug("Initializing SecurityFilterChain", "server", securityServerName)
		if err := chain.Initialize(securityServerName, mdw); err != nil {
			return err
		}
		this.logger.Debug("SecurityFilterChain initialized", "server", securityServerName)
	}

	for _, mw := range deferredPostSecurity {
		app.Use(mw)
	}
	return nil
}

func bindTxContextHandler(txMgr TransactionManager) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			prev := txMgr.GetContext()
			txMgr.SetContext(c.Request().Context())
			defer txMgr.SetContext(prev)
			return next(c)
		}
	}
}

// Run implements [BeamRunner], starting all initialized Echo servers concurrently.
func (this *DefaultEchoAppProvider) Run(wg *sync.WaitGroup) {
	this.lock.Lock()
	defer this.lock.Unlock()
	for name, app := range this.apps {
		startCfg := this.appsConfig.StartConfig(name)
		ctx, cancel := context.WithCancel(context.Background())
		this.cancels = append(this.cancels, cancel)
		wg.Go(func() {
			err := Try(func() {
				RaiseNilErr(startCfg.Start(ctx, app))
			})
			err.LogError()
		})
	}
}

// Shutdown implements [BeamShutdown] and [EchoAppProvider], gracefully stopping all started Echo servers.
func (this *DefaultEchoAppProvider) Shutdown() Error {
	this.lock.Lock()
	cancels := this.cancels
	this.cancels = nil
	this.lock.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	return nil
}

// PostConstruct implements [BeamPostConstruct], eagerly initializing only servers with
// path-mapped [EchoPathFilter]s or [EchoServer]-annotated [HttpSecurity] Beams.
func (this *DefaultEchoAppProvider) PostConstruct() Error {
	this.apps = map[string]*echo.Echo{}
	this.globalTxBound = map[string]bool{}
	this.serverHasSecurity = map[string]bool{}
	for name := range this.appsConfig.config.servers {
		if HasMappedPathFilter(this.filters[name]) || len(this.echoHttpSecurity[name]) > 0 {
			if _, err := this.provide(name); err != nil {
				return err
			}
		}
	}
	return nil
}
