// Package internal provides shared configuration binding helpers for Rays Echo
// middlewares (including sub-modules under pkg/middleware/extras).
package internal

import (
	"reflect"

	. "github.com/BeamFoundry/rays/pkg/core"
)

// EchoMwConfig binds per-server middleware configuration under the `rays.echo`
// configuration prefix and resolves the active server entry using the parent's
// [Server] / [EchoServer] annotation, defaulting to "primary".
type EchoMwConfig[T any] struct {
	ConfigurationProperties `Name:"rays.echo"`
	servers                 map[string]*T
}

// GetConfig returns the middleware configuration struct for the server associated with
// instance, falling back to the "primary" server configuration when unannotated or when
// the named server does not define an override.
func (this *EchoMwConfig[T]) GetConfig(instance any) *T {
	config := this.servers["primary"]

	if vals, err := DefaultTypeCache.ParseForInterface[Server](reflect.TypeOf(instance)); err == nil {
		if server := vals.GetOrDefault("Name", ""); server != "" {
			if cfg, ok := this.servers[server]; ok && cfg != nil && !reflect.ValueOf(cfg).Elem().IsZero() {
				config = cfg
			}
		}
	}
	return config
}
