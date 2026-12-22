// Package controllers wires Echo servers, controllers, path filters, validators,
// templates, per-controller error handlers, and rays-web-security into Rays.
package controllers

import (
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// EchoServerEvaluator evaluates the derived [EchoServer] [BeamAttribute],
// recording both the local server name under "EchoServer" (defaulting to "primary")
// and the namespaced server name "rays.echo.<name>" under the parent "Server" attribute.
type EchoServerEvaluator struct {
	EchoServer
}

var (
	_, _                               = any(&EchoServerEvaluator{}).(DerivedBeamAttributeEvaluator)
	_    DerivedBeamAttributeEvaluator = &EchoServerEvaluator{}
)

// EvaluateBeamAttribute implements [BeamAttributeEvaluator].
func (this *EchoServerEvaluator) EvaluateBeamAttribute(beam Beam) (string, Error) {
	vals, err := DefaultTypeCache.ParseForInterface[EchoServer](beam.AnnotatedType())
	if err != nil {
		return "", err
	}
	name := vals.GetOrDefault("Name", defaultServerName)
	if name == "" {
		name = defaultServerName
	}
	return name, nil
}

// EvaluateParentBeamAttribute implements [DerivedBeamAttributeEvaluator].
func (this *EchoServerEvaluator) EvaluateParentBeamAttribute(beam Beam) (string, Error) {
	return EchoServerPrefix + "." + beam.Attributes()["EchoServer"], nil
}
