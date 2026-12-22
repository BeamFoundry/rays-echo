// # Initialization
//
// This package should be blank-imported from a main file alongside rays:
//
//	package main
//
//	import (
//	  "github.com/BeamFoundry/rays"
//	  _ "github.com/BeamFoundry/rays-echo"
//	)
//
// # Packages
//
// This project organizes its code into the following packages:
//
//   - [github.com/BeamFoundry/rays-echo/pkg/core]: Base stereotypes and customization interfaces.
//   - [github.com/BeamFoundry/rays-echo/pkg/middleware]: Embeddable Echo v5 middleware adapters.
//   - [github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel]: Optional OpenTelemetry sub-module wrapping labstack/echo-otel/v5.
//   - [github.com/BeamFoundry/rays-echo/pkg/sessions]: Session store provider and built-in Gorilla session drivers.
//   - [github.com/BeamFoundry/rays-echo/pkg/template/html]: Idiomatic Go html/template Echo renderer.
//   - [github.com/BeamFoundry/rays-echo/pkg/testing]: HTTP test client and security test fixtures.
package rays_echo //nolint:revive // Matches BeamFoundry Rays adapter root package naming convention.

import (
	// Initialize default YAML configs, controllers, middlewares, and session drivers.
	_ "github.com/BeamFoundry/rays-echo/internal/autoconfig"
	_ "github.com/BeamFoundry/rays-echo/internal/controllers"
	_ "github.com/BeamFoundry/rays-echo/pkg/core"
	_ "github.com/BeamFoundry/rays-echo/pkg/middleware"
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions"
)
