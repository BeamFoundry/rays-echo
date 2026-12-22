package middleware

import (
	"errors"
	"io/fs"
	"net/http"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware/internal"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

const (
	defaultSessionCookieName         = "sessionid"
	sessionStoreContextKey           = "_rays_echo_session_store"
	sessionCookieNameContextKey      = "_rays_echo_session_cookie_name"
	sessionOptionsContextKey         = "_rays_echo_session_options"
	sessionOptionOverridesContextKey = "_rays_echo_session_option_overrides"
	sessionInitializedContextKey     = "_rays_echo_session_initialized"
	sessionDirtyContextKey           = "_rays_echo_session_dirty"
	sessionSaveErrContextKey         = "_rays_echo_session_save_err"
	sessionRotateFromContextKey      = "_rays_echo_session_rotate_from"
)

// ErrSessionStoreNotConfigured is returned by [SessionFromContext] and [GetSession]
// when the [Session] middleware has not initialized a store on the request context.
var ErrSessionStoreNotConfigured = errors.New("echo session store is not configured in context")

// SessionOptionOverrides holds explicit per-field cookie option overrides configured via YAML.
// Only non-nil fields override the corresponding fields on the store's default [sessions.Options].
type SessionOptionOverrides struct {
	Domain      *string
	Path        *string
	SameSite    *http.SameSite
	MaxAge      *int
	Secure      *bool
	HttpOnly    *bool
	Partitioned *bool
}

// SessionMiddlewareConfig holds the resolved runtime configuration for the [Session] middleware.
type SessionMiddlewareConfig struct {
	// Skipper defines a function to skip the session middleware.
	Skipper echomw.Skipper
	// Store is the [sessions.Store] backing request sessions.
	Store sessions.Store
	// Options holds an optional full [*sessions.Options] replacement applied to newly created sessions.
	// When non-nil, it takes precedence over OptionOverrides.
	Options *sessions.Options
	// OptionOverrides holds partial cookie option overrides merged onto the store's default options.
	OptionOverrides *SessionOptionOverrides
	// OnSaveError is an optional callback invoked when automatic session persistence fails during
	// the response commit hook. When nil, failures are logged via the injected Rays [Logging] service.
	OnSaveError func(c *echo.Context, err error)
	// CookieName is the default session cookie name used by [SessionFromContext].
	CookieName string
}

// SessionSkipper is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Session], to indicate when to skip this middleware.
type SessionSkipper interface {
	SessionSkipper() echomw.Skipper
}

// SessionStoreOverride is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Session], to supply a custom [sessions.Store] directly.
type SessionStoreOverride interface {
	SessionStore() sessions.Store
}

// SessionConfig is an interface an [EchoController] or [EchoPathFilter] may implement,
// if it embeds [Session], to review and customize the [*SessionMiddlewareConfig].
type SessionConfig interface {
	SessionConfig(config *SessionMiddlewareConfig)
}

// SessionSecurityConfig is an interface a [Component] may implement to customize the
// [Session] middleware when an HttpSecurity chain is active for a server instance.
type SessionSecurityConfig interface {
	SessionSecurityConfig(server string, config *SessionMiddlewareConfig)
}

type sessionConfigurationProperties struct {
	store             *string
	cookieMaxAge      *int
	cookieSecure      *bool
	cookieHTTPOnly    *bool
	cookiePartitioned *bool
	cookieName        string
	cookieDomain      string
	cookiePath        string
	cookieSameSite    string
}

type sessionConfig struct {
	session sessionConfigurationProperties
}

var _, _ = any(&EchoMwConfig[sessionConfig]{}).(Stereotype)

func (this *sessionConfig) Config() SessionMiddlewareConfig {
	cookieName := this.session.cookieName
	if cookieName == "" {
		cookieName = defaultSessionCookieName
	}

	var overrides *SessionOptionOverrides
	if this.session.cookieDomain != "" ||
		this.session.cookiePath != "" ||
		this.session.cookieSameSite != "" ||
		this.session.cookieMaxAge != nil ||
		this.session.cookieSecure != nil ||
		this.session.cookieHTTPOnly != nil ||
		this.session.cookiePartitioned != nil {
		o := &SessionOptionOverrides{
			MaxAge:      this.session.cookieMaxAge,
			Secure:      this.session.cookieSecure,
			HttpOnly:    this.session.cookieHTTPOnly,
			Partitioned: this.session.cookiePartitioned,
		}
		if this.session.cookieDomain != "" {
			domain := this.session.cookieDomain
			o.Domain = &domain
		}
		if this.session.cookiePath != "" {
			cookiePath := this.session.cookiePath
			o.Path = &cookiePath
		}
		if this.session.cookieSameSite != "" {
			sameSite := ParseSameSite(this.session.cookieSameSite)
			o.SameSite = &sameSite
		}
		overrides = o
	}

	return SessionMiddlewareConfig{
		CookieName:      cookieName,
		OptionOverrides: overrides,
	}
}

func mergeSessionOptionOverrides(base *sessions.Options, overrides *SessionOptionOverrides) sessions.Options {
	var merged sessions.Options
	if base != nil {
		merged = *base
	}
	if overrides.Domain != nil {
		merged.Domain = *overrides.Domain
	}
	if overrides.Path != nil {
		merged.Path = *overrides.Path
	}
	if overrides.SameSite != nil {
		merged.SameSite = *overrides.SameSite
	}
	if overrides.MaxAge != nil {
		merged.MaxAge = *overrides.MaxAge
	}
	if overrides.Secure != nil {
		merged.Secure = *overrides.Secure
	}
	if overrides.HttpOnly != nil {
		merged.HttpOnly = *overrides.HttpOnly
	}
	if overrides.Partitioned != nil {
		merged.Partitioned = *overrides.Partitioned
	}
	return merged
}

func storeDefaultOptions(store sessions.Store) *sessions.Options {
	switch s := store.(type) {
	case *memory.MemoryStore:
		return s.Options
	case *sessions.CookieStore:
		return s.Options
	case *sessions.FilesystemStore:
		return s.Options
	default:
		return nil
	}
}

func validateStoreCookieOptions(store sessions.Store, opts sessions.Options) Error {
	if err := memory.ValidateCookieOptions(opts); err != nil {
		return err
	}
	if _, isFS := store.(*sessions.FilesystemStore); isFS && opts.MaxAge <= 0 {
		return NewError("InvalidSessionConfig", "filesystem session store requires a positive cookieMaxAge (Gorilla treats MaxAge <= 0 as deletion)")
	}
	return nil
}

func applySessionOptions(sess *sessions.Session, opts *sessions.Options, overrides *SessionOptionOverrides) {
	if opts != nil {
		copied := *opts
		sess.Options = &copied
		return
	}
	if overrides == nil {
		return
	}
	merged := mergeSessionOptionOverrides(sess.Options, overrides)
	sess.Options = &merged
}

// IsCookieDecodeError reports whether err is a Gorilla securecookie decode/validation error
// caused by an untrusted, tampered, or rotated-key client cookie rather than a backend
// storage read error.
func IsCookieDecodeError(err error) bool {
	var scErr interface{ IsDecode() bool }
	return errors.As(err, &scErr) && scErr.IsDecode()
}

// IsRecoverableSessionReadError reports whether err represents a client-side or retired
// session read failure (a Gorilla securecookie decode/validation error or a missing
// FilesystemStore session file) where proceeding with a fresh session is safe, as opposed
// to a backend storage I/O or permission error.
func IsRecoverableSessionReadError(err error) bool {
	return IsCookieDecodeError(err) || errors.Is(err, fs.ErrNotExist)
}

// SessionFromContext returns the default [*sessions.Session] for the current Echo request
// using the cookie name configured on the [Session] middleware.
func SessionFromContext(c *echo.Context) (*sessions.Session, error) {
	name, _ := c.Get(sessionCookieNameContextKey).(string)
	if name == "" {
		name = defaultSessionCookieName
	}
	return GetSession(name, c)
}

// GetSession returns the named [*sessions.Session] from the [sessions.Store] attached to c.
//
// Configured cookie options are applied once per request for each session name (covering both
// newly created and existing sessions so cookie reissues preserve the server's cookie policy).
// When a store returns a usable fresh session alongside a decode error (per Gorilla's contract
// for rejected cookies), configured options are still applied and both the session and error
// are returned.
func GetSession(name string, c *echo.Context) (*sessions.Session, error) {
	store := SessionStoreFromContext(c)
	if store == nil {
		return nil, ErrSessionStoreNotConfigured
	}
	sess, err := store.Get(c.Request(), name)
	if sess != nil {
		initialized, _ := c.Get(sessionInitializedContextKey).(map[string]bool)
		if !initialized[name] {
			if initialized == nil {
				initialized = map[string]bool{}
				c.Set(sessionInitializedContextKey, initialized)
			}
			initialized[name] = true
			if err != nil && errors.Is(err, fs.ErrNotExist) {
				sess.ID = ""
				sess.IsNew = true
			}
			opts, _ := c.Get(sessionOptionsContextKey).(*sessions.Options)
			overrides, _ := c.Get(sessionOptionOverridesContextKey).(*SessionOptionOverrides)
			applySessionOptions(sess, opts, overrides)
		}
	}
	if err != nil {
		return sess, err
	}
	return sess, nil
}

// SessionStoreFromContext returns the [sessions.Store] attached to c by the [Session]
// middleware, or nil if unavailable.
func SessionStoreFromContext(c *echo.Context) sessions.Store {
	store, _ := c.Get(sessionStoreContextKey).(sessions.Store)
	return store
}

// MarkSessionDirty flags the active request session so the [Session] middleware saves it
// once immediately before response headers are committed.
//
// Callers writing raw Echo responses (such as c.JSON or c.String) that need to abort the
// response if session persistence fails should call [SaveSessionIfDirty] explicitly before
// writing response headers.
func MarkSessionDirty(c *echo.Context) {
	c.Set(sessionDirtyContextKey, true)
	c.Set(sessionSaveErrContextKey, nil)
}

// MarkSessionRotate records oldID as a predecessor session to retire only after the
// replacement session is successfully persisted, and marks the session dirty.
func MarkSessionRotate(c *echo.Context, oldID string) {
	if oldID != "" {
		c.Set(sessionRotateFromContextKey, oldID)
	}
	MarkSessionDirty(c)
}

type sessionRotator interface {
	RotateSave(r *http.Request, w http.ResponseWriter, oldID string, session *sessions.Session) error
}

type headerOnlyResponseWriter struct {
	http.ResponseWriter
	header http.Header
}

func (w *headerOnlyResponseWriter) Header() http.Header {
	return w.header
}

func retireOldSession(r *http.Request, store sessions.Store, name, oldID string, opts *sessions.Options) {
	if deleter, ok := store.(interface{ Delete(string) }); ok {
		deleter.Delete(oldID)
		return
	}
	retired := sessions.NewSession(store, name)
	retired.ID = oldID
	retired.IsNew = false
	var delOpts sessions.Options
	if opts != nil {
		delOpts = *opts
	}
	delOpts.MaxAge = -1
	retired.Options = &delOpts
	//nolint:errcheck // Best-effort predecessor retirement after replacement session is persisted.
	_ = store.Save(r, &headerOnlyResponseWriter{header: http.Header{}}, retired)
}

// SaveSessionIfDirty persists the default request session if it has been marked dirty.
// If a previous save attempt in the same request already failed, it returns the retained
// error without retrying the save.
func SaveSessionIfDirty(c *echo.Context) error {
	if dirty, _ := c.Get(sessionDirtyContextKey).(bool); !dirty {
		return nil
	}
	if prevErr, ok := c.Get(sessionSaveErrContextKey).(error); ok && prevErr != nil {
		return prevErr
	}
	name, _ := c.Get(sessionCookieNameContextKey).(string)
	if name == "" {
		name = defaultSessionCookieName
	}
	sess, err := GetSession(name, c)
	if err != nil && (sess == nil || !IsRecoverableSessionReadError(err)) {
		c.Set(sessionSaveErrContextKey, err)
		return err
	}
	if sess.Options != nil {
		if vErr := memory.ValidateCookieOptions(*sess.Options); vErr != nil {
			c.Set(sessionSaveErrContextKey, vErr)
			return vErr
		}
	}
	oldID, _ := c.Get(sessionRotateFromContextKey).(string)
	store := SessionStoreFromContext(c)
	var saveErr error
	if oldID != "" {
		if rotator, ok := store.(sessionRotator); ok {
			saveErr = rotator.RotateSave(c.Request(), c.Response(), oldID, sess)
		} else {
			saveErr = sess.Save(c.Request(), c.Response())
			if saveErr == nil {
				retireOldSession(c.Request(), store, name, oldID, sess.Options)
			}
		}
	} else {
		saveErr = sess.Save(c.Request(), c.Response())
	}
	if saveErr != nil {
		c.Set(sessionSaveErrContextKey, saveErr)
		return saveErr
	}
	c.Set(sessionRotateFromContextKey, "")
	c.Set(sessionDirtyContextKey, false)
	return nil
}

// [Session] is a middleware to be embedded directly inside an [EchoController] or
// [EchoPathFilter], backed by [github.com/gorilla/sessions].
//
// NOTE: This middleware is marked with [PostAuthorisationFilter]. When used with
// rays-web-security, embedded instances are skipped and managed automatically by the
// security filter chain. In standalone apps without HttpSecurity, embed [Session] at most
// once per request path (Gorilla's request registry keys sessions by cookie name per request).
//
// WARNING: By default, all Echo servers share the primary session store and default
// cookie name ("sessionid"), allowing a single authenticated session to span multiple
// listeners when desired. To isolate authentication realms between Echo servers, configure
// a distinct named store instance (for example, `store: "memory:admin"`) and/or a distinct
// `cookieName` per server. Note that for Gorilla's `cookie:<name>` and `filesystem:<name>`
// drivers, unconfigured named instances inherit `"primary"`'s keys (and directory path for
// filesystem), so define distinct `keyPairs` (and `path` for filesystem) or distinct
// `cookieName` values when isolating realms with Gorilla drivers.
//
// # Example
//
//	type ApiController struct {
//		EchoController
//		RequestMapping `Path:"/api"`
//		Session
//		Csrf
//	}
//
//	func (this *ApiController) SessionConfig(config *middleware.SessionMiddlewareConfig) {
//		config.CookieName = "app_session"
//	}
//
// # Configuration
//
// Its configuration is resolved from Rays configuration properties and optional interfaces
// implemented on the parent [EchoController] or [EchoPathFilter]:
// [SessionSkipper], [SessionStoreOverride], and [SessionConfig] (plus [SessionSecurityConfig]
// when managed by rays-web-security).
//
// # Properties mapping :
//
//	rays:
//		echo:
//			servers:
//				primary:
//					session:
//						store: null
//						cookieName: "sessionid"
//						cookieDomain: ""
//						cookiePath: ""
//						cookieSameSite: ""
//						cookieMaxAge: null
//						cookieSecure: null
//						cookieHTTPOnly: null
//						cookiePartitioned: null
type Session struct {
	PostAuthorisationFilter
	config        *EchoMwConfig[sessionConfig] `@:"Inject"`
	storeProvider SessionStoreProvider         `@:"Inject"`
	logger        Logging                      `@:"Inject"`
	cfg           *SessionMiddlewareConfig
}

var (
	_ EchoHandler            = &Session{}
	_ InnerBeamPostConstruct = &Session{}
)

// PostConstruct implements [InnerBeamPostConstruct].
func (this *Session) PostConstruct(parent any) Error {
	raw := this.config.GetConfig(parent)
	cfg := raw.Config()

	storeName := "default"
	if raw.session.store != nil {
		storeName = *raw.session.store
	}
	store, err := this.storeProvider.Provide(storeName)
	if err != nil {
		return err
	}
	cfg.Store = store

	if skipper, ok := parent.(SessionSkipper); ok {
		cfg.Skipper = skipper.SessionSkipper()
	}
	if override, ok := parent.(SessionStoreOverride); ok {
		if store := override.SessionStore(); store != nil {
			cfg.Store = store
		}
	}
	if customizer, ok := parent.(SessionConfig); ok {
		customizer.SessionConfig(&cfg)
	}
	switch {
	case cfg.Options != nil:
		if err := validateStoreCookieOptions(cfg.Store, *cfg.Options); err != nil {
			return err
		}
	case cfg.OptionOverrides != nil:
		if base := storeDefaultOptions(cfg.Store); base != nil {
			merged := mergeSessionOptionOverrides(base, cfg.OptionOverrides)
			if err := validateStoreCookieOptions(cfg.Store, merged); err != nil {
				return err
			}
		} else if cfg.OptionOverrides.Secure != nil && !*cfg.OptionOverrides.Secure {
			merged := mergeSessionOptionOverrides(nil, cfg.OptionOverrides)
			if err := memory.ValidateCookieOptions(merged); err != nil {
				return err
			}
		}
	default:
		if fsStore, ok := cfg.Store.(*sessions.FilesystemStore); ok && fsStore.Options != nil {
			if err := validateStoreCookieOptions(cfg.Store, *fsStore.Options); err != nil {
				return err
			}
		}
	}
	this.cfg = &cfg
	return nil
}

// Handler implements [EchoHandler].
func (this *Session) Handler() echo.MiddlewareFunc {
	cfg := *this.cfg
	logger := this.logger
	reportSaveError := func(c *echo.Context, saveErr error) {
		if cfg.OnSaveError != nil {
			cfg.OnSaveError(c, saveErr)
		} else {
			logger.Error("Failed to persist session before response commit", "error", saveErr)
		}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if cfg.Skipper != nil && cfg.Skipper(c) {
				return next(c)
			}

			c.Set(sessionStoreContextKey, cfg.Store)
			c.Set(sessionCookieNameContextKey, cfg.CookieName)
			if cfg.Options != nil {
				c.Set(sessionOptionsContextKey, cfg.Options)
			}
			if cfg.OptionOverrides != nil {
				c.Set(sessionOptionOverridesContextKey, cfg.OptionOverrides)
			}

			saveErrReported := false
			reportOnce := func(saveErr error) {
				if !saveErrReported {
					saveErrReported = true
					reportSaveError(c, saveErr)
				}
			}

			if resp, err := echo.UnwrapResponse(c.Response()); err == nil {
				resp.Before(func() {
					if saveErr := SaveSessionIfDirty(c); saveErr != nil {
						reportOnce(saveErr)
					}
				})
			}

			err := next(c)
			if saveErr := SaveSessionIfDirty(c); saveErr != nil {
				if err == nil {
					return saveErr
				}
				reportOnce(saveErr)
			}
			return err
		}
	}
}

// Ensure net/http is referenced for doc link compatibility.
var _ http.SameSite = http.SameSiteLaxMode
