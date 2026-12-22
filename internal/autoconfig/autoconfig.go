// Package autoconfig embeds default Rays Echo YAML configuration files and
// conditionally registers Echo's [SecurityEngine] when the Echo stack is active.
package autoconfig

import (
	"embed"

	"github.com/BeamFoundry/rays"
	"github.com/BeamFoundry/rays-echo/internal/controllers"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
)

//go:embed config/*.yaml
var configFS embed.FS

func init() {
	//nolint:errcheck // Default embedded config registration at package init cannot return an error.
	_ = rays.ApplicationContext().AddDefaultConfigFS(configFS)
}

// EchoAutoConfiguration conditionally registers Echo autoconfiguration Beams
// only when the Echo stack is actually used by the application.
type EchoAutoConfiguration struct {
	Configuration
}

var _, _ = any(&EchoAutoConfiguration{}).(Stereotype)

// SecurityEngine registers a [DefaultSecurityEngine] for Rays Echo when at least one
// Echo controller, path-mapped [EchoPathFilter], or [EchoServer]-annotated [HttpSecurity]
// is registered. Returning nil causes Rays to unregister the Beam so an inactive Echo stack
// does not advertise itself when another web framework is selected (e.g., via ConditionalOnProfile).
func (this *EchoAutoConfiguration) SecurityEngine(
	that struct {
		httpSecurity map[string][]*HttpSecurity          `@:"Inject{GroupBy=EchoServer}"`
		controllers  []*controllers.EchoControllerConfig `@:"Inject"`
		filters      []EchoPathFilter                    `@:"Inject"`
	},
) SecurityEngine {
	if len(that.controllers) > 0 || controllers.HasMappedPathFilter(that.filters) || len(that.httpSecurity) > 0 {
		return DefaultSecurityEngine{}.New(controllers.EchoServerPrefix)
	}
	return nil
}
