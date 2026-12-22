package controllers

import (
	"reflect"
	"slices"
	"strings"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/util"
	. "github.com/BeamFoundry/rays/pkg/web"
)

// EchoServerPrefix is the parent Server attribute namespace prefix for Rays Echo servers.
const EchoServerPrefix = "rays.echo"

const defaultServerName = "primary"

// HasRequestMappingPath reports whether pathFilter embeds a [RequestMapping] with a non-empty Path tag.
func HasRequestMappingPath(pathFilter EchoPathFilter) bool {
	if pathFilter == nil {
		return false
	}
	field := DefaultTypeCache.FindFieldWithAnnotation[RequestMapping](reflect.TypeOf(pathFilter))
	if field == nil {
		return false
	}
	p, ok := field.Tag.Lookup("Path")
	return ok && p != ""
}

// HasMappedPathFilter reports whether any filter in filters has a non-empty [RequestMapping] Path.
func HasMappedPathFilter(filters []EchoPathFilter) bool {
	return slices.ContainsFunc(filters, HasRequestMappingPath)
}

// CopyPrivateToPublic copies matching unexported fields from source pointer to exported fields
// of the same name and type on destination pointer.
func CopyPrivateToPublic(source, destination any) {
	st := reflect.TypeOf(source).Elem()
	dt := reflect.TypeOf(destination).Elem()
	for i := range st.NumField() {
		capitalized := CaseUtils(st.Field(i).Name).Capitalize().String()
		if dst, ok := dt.FieldByName(capitalized); ok {
			field := reflect.ValueOf(source).Elem().Field(i)
			if field.Kind() == reflect.Pointer {
				if field.IsNil() {
					continue
				}
				field = field.Elem()
			}
			if field.Type() != dst.Type {
				continue
			}
			value := UnprotectValue(field)
			reflect.ValueOf(destination).Elem().FieldByName(capitalized).Set(value)
		}
	}
}

// matchPathPrefix checks whether reqPath matches prefix on a path segment boundary.
func matchPathPrefix(reqPath, prefix string) bool {
	if prefix == "" || prefix == "/" {
		return true
	}
	trimmed := strings.TrimSuffix(prefix, "/")
	if reqPath == trimmed {
		return true
	}
	return strings.HasPrefix(reqPath, trimmed+"/")
}
