// Package gorilla provides configuration and override types for Gorilla's built-in
// [sessions.CookieStore] and [sessions.FilesystemStore] session drivers.
package gorilla

import (
	"github.com/gorilla/sessions"
)

// CookieStoreConfig holds configuration options for creating a [*sessions.CookieStore].
//
// NOTE: Gorilla's CookieStore is stateless — session data lives entirely in the client cookie.
// Logging out expires the browser cookie, but a previously copied cookie remains valid until
// its MaxAge expires or the signing/encryption key is rotated. Use a server-side store (such as
// memory or filesystem) when immediate server-side logout revocation is required.
//
// NOTE: Named cookie instances (e.g. "cookie:admin") fall back to the "primary" configuration
// when omitted in YAML; configure distinct KeyPairs (and/or distinct cookieName values) to
// isolate authentication realms between servers.
type CookieStoreConfig struct {
	// KeyPairs holds alternating authentication and optional encryption keys passed to
	// [sessions.NewCookieStore].
	KeyPairs [][]byte
	// Options defines default cookie attributes applied to newly created sessions.
	Options sessions.Options
}

// CookieStoreConfigOverride is an interface a [core.Component] may implement to customize
// the [CookieStoreConfig] used when creating a named cookie session store instance.
type CookieStoreConfigOverride interface {
	CookieStoreConfigOverride(instance string, config *CookieStoreConfig)
}

// FilesystemStoreConfig holds configuration options for creating a [*sessions.FilesystemStore].
//
// NOTE: Named filesystem instances (e.g. "filesystem:admin") fall back to the "primary"
// configuration when omitted in YAML; configure distinct Path directories and KeyPairs (and/or
// distinct cookieName values) to isolate authentication realms between servers.
type FilesystemStoreConfig struct {
	// Path specifies the directory where session files are stored. Empty uses [os.TempDir].
	Path string
	// KeyPairs holds alternating authentication and optional encryption keys passed to
	// [sessions.NewFilesystemStore].
	KeyPairs [][]byte
	// Options defines default cookie attributes applied to newly created sessions.
	Options sessions.Options
	// MaxLength limits the maximum size of a serialized session file (bytes).
	MaxLength int
}

// FilesystemStoreConfigOverride is an interface a [core.Component] may implement to customize
// the [FilesystemStoreConfig] used when creating a named filesystem session store instance.
type FilesystemStoreConfigOverride interface {
	FilesystemStoreConfigOverride(instance string, config *FilesystemStoreConfig)
}
