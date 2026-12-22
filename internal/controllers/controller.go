package controllers

import (
	"fmt"
	"reflect"
	"runtime"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/web"
)

// RequestMappingMethods enumerates HTTP methods accepted in [RequestMapping] `Method` tags.
type RequestMappingMethods struct {
	GET,
	HEAD,
	POST,
	PUT,
	PATCH,
	DELETE,
	CONNECT,
	OPTIONS,
	TRACE,
	QUERY,
	ALL Enum[RequestMappingMethods]
}

// RequestMappingMethod is an enum value of [RequestMappingMethods].
type RequestMappingMethod = Enum[RequestMappingMethods]

type echoRouteRegistrar interface {
	Add(method, path string, handler echo.HandlerFunc, middleware ...echo.MiddlewareFunc) echo.RouteInfo
	Any(path string, handler echo.HandlerFunc, middleware ...echo.MiddlewareFunc) echo.RouteInfo
}

func sameError(a, b error) bool {
	va := reflect.ValueOf(a)
	if va.Comparable() {
		//nolint:err113,errorlint // Intentional exact identity check before cause-matching fallback.
		return a == b
	}
	//nolint:gosec // Read-only interface header identity check for non-comparable errors.
	return *(*[2]uintptr)(unsafe.Pointer(&a)) == *(*[2]uintptr)(unsafe.Pointer(&b))
}

func matchesError(err, target error) bool {
	for err != nil {
		if sameError(err, target) {
			return true
		}
		if x, ok := err.(interface{ Is(error) bool }); ok && x.Is(target) {
			return true
		}
		//nolint:errorlint // Manual error chain traversal for non-comparable error types.
		switch x := err.(type) {
		case interface{ Unwrap() error }:
			err = x.Unwrap()
		case interface{ Unwrap() []error }:
			for _, u := range x.Unwrap() {
				if matchesError(u, target) {
					return true
				}
			}
			return false
		default:
			return false
		}
	}
	return false
}

// routeErrorHandlerMiddleware binds a controller's [echo.HTTPErrorHandler] for the duration
// of a routed endpoint and its route-level middlewares, restoring the previous handler on success.
func routeErrorHandlerMiddleware(errHandler echo.HTTPErrorHandler) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			prev := c.Get(errorHandlerContextKey)
			c.Set(errorHandlerContextKey, errHandler)
			err := next(c)
			if err == nil {
				c.Set(errorHandlerContextKey, prev)
			}
			return err
		}
	}
}

// scopedMethodlessErrorMiddleware scopes a methodless controller's [echo.HTTPErrorHandler]
// exclusively to its own middlewares (before and after downstream execution, including panics),
// without hijacking errors from downstream routes, unmatched 404s, or downstream controllers
// that define their own [EchoErrorHandler].
var scopedErrStateSeq atomic.Uint64

type scopedErrorState struct {
	prev               any
	downstreamErr      error
	downstreamHandler  any
	downstreamPanicked bool
	enteredDownstream  bool
}

func scopedMethodlessErrorMiddleware(path string, errHandler echo.HTTPErrorHandler, ownMiddlewares []echo.MiddlewareFunc) echo.MiddlewareFunc {
	stateKey := fmt.Sprintf("_rays_echo_scoped_err_%d", scopedErrStateSeq.Add(1))
	return func(downstream echo.HandlerFunc) echo.HandlerFunc {
		boundary := func(c *echo.Context) error {
			st, _ := c.Get(stateKey).(*scopedErrorState)
			st.enteredDownstream = true
			st.downstreamPanicked = true
			c.Set(errorHandlerContextKey, st.prev)
			err := downstream(c)
			st.downstreamPanicked = false
			if err != nil {
				st.downstreamErr = err
				st.downstreamHandler = c.Get(errorHandlerContextKey)
			} else {
				c.Set(errorHandlerContextKey, errHandler)
			}
			return err
		}

		chain := boundary
		for _, mw := range slices.Backward(ownMiddlewares) {
			chain = mw(chain)
		}

		return func(c *echo.Context) error {
			if !matchPathPrefix(c.Request().URL.Path, path) {
				return downstream(c)
			}

			st := &scopedErrorState{prev: c.Get(errorHandlerContextKey)}
			c.Set(stateKey, st)

			returned := false
			defer func() {
				c.Set(stateKey, nil)
				if !returned {
					if !st.enteredDownstream || !st.downstreamPanicked {
						c.Set(errorHandlerContextKey, errHandler)
					}
				}
			}()

			c.Set(errorHandlerContextKey, errHandler)
			err := chain(c)
			returned = true

			if err == nil {
				c.Set(errorHandlerContextKey, st.prev)
				return nil
			}
			if st.downstreamErr != nil && matchesError(err, st.downstreamErr) {
				c.Set(errorHandlerContextKey, st.downstreamHandler)
				return err
			}
			c.Set(errorHandlerContextKey, errHandler)
			return err
		}
	}
}

// EchoControllerConfig wires an individual [EchoController] Beam's routes, middlewares,
// transaction context binding, and optional [EchoErrorHandler] onto its target [*echo.Echo].
type EchoControllerConfig struct {
	provider  *DefaultEchoAppProvider `@:"Inject"`
	logger    Logging                 `@:"Inject"`
	container InitializingContext
	parent    Beam
}

// New creates a new [*EchoControllerConfig] for the controller Beam parent.
func (this EchoControllerConfig) New(parent Beam, container InitializingContext) *EchoControllerConfig {
	this.parent = parent
	this.container = container
	return &this
}

func isPromotedAutoMethod(parentType reflect.Type, m *reflect.Method) bool {
	pc := m.Func.Pointer()
	f := runtime.FuncForPC(pc)
	fn, _ := f.FileLine(f.Entry())
	if fn != "<autogenerated>" {
		return false
	}
	if valMethod, ok := parentType.Elem().MethodByName(m.Name); ok {
		vf := runtime.FuncForPC(valMethod.Func.Pointer())
		vfn, _ := vf.FileLine(vf.Entry())
		return vfn == "<autogenerated>"
	}
	return true
}

func (this *EchoControllerConfig) getControllerMethods() []*ControllerMethod {
	methods := []*ControllerMethod{}
	for m := range this.parent.Type().Methods() {
		if isPromotedAutoMethod(this.parent.Type(), &m) {
			continue
		}
		if method, found := (ControllerMethod{}).FromMethod(&m); found {
			this.logger.Debug("Detected Echo controller method", "controller", this.parent.Type(), "method", m.Name)
			methods = append(methods, method)
		}
	}
	return methods
}

// PostConstruct implements [BeamPostConstruct], registering routes and middlewares onto Echo.
func (this *EchoControllerConfig) PostConstruct() Error {
	this.logger.Debug("Processing Echo controller", "type", this.parent.Type())
	instance := this.container.GetInstance(this.parent)
	app, serverName, err := this.provider.provideFor(this.parent.Type())
	if err != nil {
		return err
	}

	hasSecurity := this.provider.hasSecurityFor(serverName)

	var errHandler echo.HTTPErrorHandler
	if eh, ok := instance.(EchoErrorHandler); ok {
		errHandler = eh.ErrorHandler()
	}

	methods := this.getControllerMethods()
	ctrlMiddlewares := collectInstanceMiddlewares(reflect.ValueOf(instance))
	if hasSecurity {
		ctrlMiddlewares = slices.DeleteFunc(ctrlMiddlewares, isSecurityEventFilter)
	}

	var router echoRouteRegistrar = app
	var routerPath string

	if field := FindFieldWithAnnotation[RequestMapping](this.parent.Type()); field == nil {
		this.logger.Info("Created Echo controller without path", "controller", this.parent.Type())
	} else if path, ok := field.Tag.Lookup("Path"); !ok || path == "" {
		this.logger.Info("Created Echo controller without path", "controller", this.parent.Type())
	} else {
		this.logger.Info("Created Echo controller with path", "controller", this.parent.Type(), "path", path)
		routerPath = path
		if len(methods) == 0 {
			if len(ctrlMiddlewares) > 0 {
				mws := make([]echo.MiddlewareFunc, 0, len(ctrlMiddlewares))
				for _, mw := range ctrlMiddlewares {
					mws = append(mws, mw.handler)
				}
				if errHandler != nil {
					app.Use(scopedMethodlessErrorMiddleware(path, errHandler, mws))
				} else {
					app.Use(wrapScopedMiddlewares(path, "", mws))
				}
			}
			return nil
		}
		router = app.Group(path)
	}

	for _, method := range methods {
		defaultIn := []reflect.Value{}
		annotatedType := reflect.TypeFor[struct{}]()
		var preTxMws, postTxMws []echo.MiddlewareFunc
		appendMw := func(mw embeddedMiddleware) {
			if mw.preTx {
				preTxMws = append(preTxMws, mw.handler)
				return
			}
			postTxMws = append(postTxMws, mw.handler)
		}

		mt := method.Method()
		if aType, aValue := this.container.GetMethodAnnotedType(mt); aValue.IsValid() {
			this.logger.Trace("Anonymous field", "type", aValue.Type())
			annotatedType = aType
			if err := this.container.InjectMethodAnnotedValue(aValue, instance); err != nil {
				return err
			}

			methodMws := collectInstanceMiddlewares(aValue)
			if hasSecurity {
				methodMws = slices.DeleteFunc(methodMws, isSecurityEventFilter)
			}
			methodMwByType := map[reflect.Type]embeddedMiddleware{}
			for _, mw := range methodMws {
				methodMwByType[mw.fieldType] = mw
			}

			for _, mw := range ctrlMiddlewares {
				if override, ok := methodMwByType[mw.fieldType]; ok {
					appendMw(override)
				} else {
					appendMw(mw)
				}
			}
			for _, mw := range methodMws {
				if !slices.ContainsFunc(ctrlMiddlewares, func(c embeddedMiddleware) bool {
					return c.fieldType == mw.fieldType
				}) {
					appendMw(mw)
				}
			}
			defaultIn = append(defaultIn, aValue)
		} else {
			for _, mw := range ctrlMiddlewares {
				appendMw(mw)
			}
		}

		routePath := ""
		routeMethod := RequestMappingMethod{}.New().GET
		logger := this.logger.With("controller", this.parent.Type(), "method", mt.Name, "type", mt.Type)
		if field := FindFieldWithAnnotation[RequestMapping](annotatedType); field != nil {
			if path, ok := field.Tag.Lookup("Path"); ok && path != "" {
				routePath = path
			} else if routerPath == "" {
				logger.Error("No RequestMapping Path, neither on the Controller or Method")
				continue
			}
			if m, ok := field.Tag.Lookup("Method"); ok && m != "" {
				if err := routeMethod.From(m); err != nil {
					this.logger.Error("IllegalArgumentException", fmt.Sprintf("Method %s is invalid", m))
					continue
				}
			}
		} else if routerPath == "" {
			logger.Error("No RequestMapping Path, neither on the Controller or Method")
			continue
		}

		handler := method.Handler(defaultIn, instance)
		if handler == nil {
			logger.Error("Controller method factory returned nil handler")
			continue
		}

		routeMiddlewares := make([]echo.MiddlewareFunc, 0, len(preTxMws)+len(postTxMws)+2)
		if errHandler != nil {
			routeMiddlewares = append(routeMiddlewares, routeErrorHandlerMiddleware(errHandler))
		}
		routeMiddlewares = append(routeMiddlewares, preTxMws...)
		if txMgr, ok := this.provider.txManager.Get(); ok && (len(preTxMws) > 0 || !this.provider.hasGlobalTxBinding(serverName)) {
			routeMiddlewares = append(routeMiddlewares, bindTxContextHandler(txMgr))
		}
		routeMiddlewares = append(routeMiddlewares, postTxMws...)

		switch routeMethod {
		case RequestMappingMethod{}.New().ALL:
			router.Any(routePath, handler, routeMiddlewares...)
		default:
			router.Add(routeMethod.String(), routePath, handler, routeMiddlewares...)
		}

		this.logger.Info("Created Echo controller method", "name", mt.Name, "http_method", routeMethod, "http_path", routePath)
	}

	return nil
}
