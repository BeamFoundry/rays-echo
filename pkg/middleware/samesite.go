// Package middleware provides embeddable Echo v5 middleware adapters configured via
// Rays YAML configuration properties and parent customization interfaces.
package middleware

import (
	"net/http"

	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
)

// ParseSameSite converts a YAML string ("Default", "Lax", "Strict", "None") into an
// [http.SameSite] value, defaulting to [http.SameSiteLaxMode].
func ParseSameSite(val string) http.SameSite {
	return memory.ParseSameSite(val)
}
