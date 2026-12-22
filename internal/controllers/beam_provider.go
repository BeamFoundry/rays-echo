package controllers

import (
	"reflect"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

// EchoControllerBeamProvider discovers structs embedding [EchoController] (or [Controller])
// and registers both the controller Beam and its companion [*EchoControllerConfig] Beam.
type EchoControllerBeamProvider struct {
	EchoController
}

var (
	_    BeamProvider = &EchoControllerBeamProvider{}
	_, _              = any(&EchoControllerBeamProvider{}).(BeamProvider)
)

// ProvideBeam implements [BeamProvider].
func (this *EchoControllerBeamProvider) ProvideBeam(instance reflect.Type, container InitializingContext) (parent Beam, controller []Beam, err Error) {
	err = Try(func() {
		parentBuilder := RaiseVal(NewBeamBuilder(instance))
		parent = RaiseVal(parentBuilder.Build())
		echoControllerBuilder := RaiseVal(NewBeamBuilder(EchoControllerConfig{}.New(parent, container)))
		beam := RaiseVal(echoControllerBuilder.Build())
		controller = []Beam{beam}
	})
	return parent, controller, err
}
