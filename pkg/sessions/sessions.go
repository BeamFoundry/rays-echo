// Package sessions provides configurable [sessions.Store] discovery and built-in
// Gorilla session store drivers (in-memory, cookie, and filesystem) for Rays Echo.
package sessions

import (
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/gorilla" // register cookie and filesystem drivers
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"  // register in-memory driver
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions/internal"        // register SessionStoreProviderService
)
