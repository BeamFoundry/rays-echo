// Package internal provides shared configuration binding helpers for Rays Echo
// middlewares (including sub-modules under pkg/middleware/extras).
package internal

import (
	"reflect"

	. "github.com/BeamFoundry/rays/pkg/core"
)

// ServerNameProvider may be implemented by dynamic components (such as prototype
// security handlers) whose target Echo server name is supplied at runtime rather
// than via a static [Server] / [EchoServer] struct tag.
type ServerNameProvider interface {
	ServerName() string
}

// EchoMwConfig binds per-server middleware configuration under the `rays.echo`
// configuration prefix and resolves the active server entry using [ServerNameProvider]
// or the parent's [Server] / [EchoServer] annotation, defaulting to "primary".
type EchoMwConfig[T any] struct {
	ConfigurationProperties `Name:"rays.echo"`
	servers                 map[string]*T
}

// GetConfig returns the middleware configuration struct for the server associated with
// instance, falling back to the "primary" server configuration when unannotated or when
// the named server does not define an override.
func (this *EchoMwConfig[T]) GetConfig(instance any) *T {
	config := this.servers["primary"]

	var server string
	if provider, ok := instance.(ServerNameProvider); ok {
		server = provider.ServerName()
	} else if vals, err := DefaultTypeCache.ParseForInterface[Server](reflect.TypeOf(instance)); err == nil {
		server = vals.GetOrDefault("Name", "")
	}
	if server != "" {
		if cfg, ok := this.servers[server]; ok && cfg != nil && !reflect.ValueOf(cfg).Elem().IsZero() {
			config = cfg
		}
	}
	return config
}
