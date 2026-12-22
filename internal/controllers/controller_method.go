package controllers

import (
	"net/http"
	"reflect"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays/pkg/lang"
)

type echoMethodFunc struct {
	CANONICAL         echo.HandlerFunc
	CANONICAL_VOID    func(*echo.Context)
	HTTP_HANDLER_FUNC func() http.HandlerFunc
	HTTP_HANDLER      func() http.Handler
	HTTP_FUNC         func(http.ResponseWriter, *http.Request)
}

type echoFactoryMethodFunc struct {
	CANONICAL_FACTORY      func() echo.HandlerFunc
	CANONICAL_VOID_FACTORY func() func(*echo.Context)
	HTTP_FUNC_FACTORY      func() func(http.ResponseWriter, *http.Request)
}

// ControllerMethods enumerates all supported Echo controller endpoint method signatures.
type ControllerMethods struct {
	CANONICAL,
	CANONICAL_VOID,
	HTTP_HANDLER_FUNC,
	HTTP_HANDLER,
	HTTP_FUNC,
	CANONICAL_FACTORY,
	CANONICAL_VOID_FACTORY,
	HTTP_FUNC_FACTORY Enum[ControllerMethods]
}

// ControllerMethod represents a validated Echo controller endpoint method and constructs
// its executable [echo.HandlerFunc].
type ControllerMethod struct {
	method *reflect.Method
	Enum[ControllerMethods]
	hasAnnotation bool
}

func extractError(out []reflect.Value) error {
	if !out[0].IsNil() {
		ret, _ := out[0].Interface().(error)
		return ret
	}
	return nil
}

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice, reflect.UnsafePointer:
		return rv.IsNil()
	default:
		return false
	}
}

func (this *ControllerMethod) callFactory(defaults []reflect.Value, instance any) any {
	in := make([]reflect.Value, 0, 1+len(defaults))
	in = append(in, reflect.ValueOf(instance))
	in = append(in, defaults...)
	out := this.method.Func.Call(in)
	res := out[0].Interface()
	if isNilValue(res) {
		return nil
	}
	return res
}

func adaptToEchoHandler(rh any) echo.HandlerFunc {
	if isNilValue(rh) {
		return nil
	}
	switch h := rh.(type) {
	case echo.HandlerFunc:
		return h
	case func(*echo.Context) error:
		return h
	case func(*echo.Context):
		return func(c *echo.Context) error {
			h(c)
			return nil
		}
	case http.HandlerFunc:
		return echo.WrapHandler(h)
	case http.Handler:
		return echo.WrapHandler(h)
	default:
		fn := h.(func(http.ResponseWriter, *http.Request))
		return echo.WrapHandler(http.HandlerFunc(fn))
	}
}

// Handler builds the [echo.HandlerFunc] for this controller method.
// Factory methods are invoked once at registration time; unannotated direct methods use
// a zero-reflection bound method expression; annotated direct methods use stack-allocated
// reflection call slices.
func (this *ControllerMethod) Handler(defaults []reflect.Value, instance any) echo.HandlerFunc {
	methods := Enum[ControllerMethods]{}.New()

	switch this.Enum {
	case methods.HTTP_HANDLER,
		methods.HTTP_HANDLER_FUNC,
		methods.CANONICAL_FACTORY,
		methods.CANONICAL_VOID_FACTORY,
		methods.HTTP_FUNC_FACTORY:
		return adaptToEchoHandler(this.callFactory(defaults, instance))
	}

	if !this.hasAnnotation {
		return adaptToEchoHandler(reflect.ValueOf(instance).Method(this.method.Index).Interface())
	}

	fn := this.method.Func
	recv := reflect.ValueOf(instance)
	def := defaults[0]

	switch this.Enum {
	case methods.CANONICAL:
		return func(c *echo.Context) error {
			in := [3]reflect.Value{recv, def, reflect.ValueOf(c)}
			return extractError(fn.Call(in[:]))
		}
	case methods.CANONICAL_VOID:
		return func(c *echo.Context) error {
			in := [3]reflect.Value{recv, def, reflect.ValueOf(c)}
			fn.Call(in[:])
			return nil
		}
	default:
		// methods.HTTP_FUNC
		return echo.WrapHandler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			in := [4]reflect.Value{recv, def, reflect.ValueOf(&w).Elem(), reflect.ValueOf(req)}
			fn.Call(in[:])
		}))
	}
}

func (this *ControllerMethod) isAnonymousStruct(m reflect.Type) bool {
	if m.Name() != "" {
		return false
	}
	if m.Kind() == reflect.Pointer {
		m = m.Elem()
	}
	return m.Kind() == reflect.Struct && m.Name() == "" && m.PkgPath() == ""
}

func matchMethodSet(m, set reflect.Type, skip int) (string, bool) {
field:
	for field := range set.Fields() {
		f := field.Type
		if f.NumOut() != m.NumOut() {
			continue
		}
		if f.NumOut() > 1 || (f.NumOut() == 1 && f.Out(0) != m.Out(0)) {
			continue
		}
		if f.NumIn()+skip != m.NumIn() {
			continue
		}
		for j := range f.NumIn() {
			if f.In(j) != m.In(j+skip) {
				continue field
			}
		}
		return field.Name, true
	}
	return "", false
}

// FromMethod inspects method and returns a [*ControllerMethod] if its signature matches
// one of the supported Echo endpoint or annotated factory signatures.
func (this ControllerMethod) FromMethod(method *reflect.Method) (*ControllerMethod, bool) {
	m := method.Type

	skip := 1
	if m.NumIn() > skip && this.isAnonymousStruct(m.In(skip)) {
		skip++
		this.hasAnnotation = true
	}
	this.method = method

	if name, ok := matchMethodSet(m, reflect.TypeFor[echoMethodFunc](), skip); ok {
		if err := this.From(name); err == nil {
			return &this, true
		}
	}

	if this.hasAnnotation {
		if name, ok := matchMethodSet(m, reflect.TypeFor[echoFactoryMethodFunc](), skip); ok {
			if err := this.From(name); err == nil {
				return &this, true
			}
		}
	}

	return nil, false
}

// Method returns the underlying [*reflect.Method].
func (this *ControllerMethod) Method() *reflect.Method {
	return this.method
}
