package middleware_test

import (
	"crypto/subtle"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"

	"github.com/labstack/echo/v5"
	echomw "github.com/labstack/echo/v5/middleware"

	"github.com/gorilla/sessions"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/middleware"
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type failingSessionStore struct{}

func (failingSessionStore) Get(_ *http.Request, _ string) (*sessions.Session, error) {
	return nil, errors.New("store failure")
}

func (failingSessionStore) New(_ *http.Request, _ string) (*sessions.Session, error) {
	return nil, errors.New("store failure")
}

func (failingSessionStore) Save(_ *http.Request, _ http.ResponseWriter, _ *sessions.Session) error {
	return errors.New("store failure")
}

type deleterOnlyStore struct {
	deleted []string
}

func (s *deleterOnlyStore) Get(r *http.Request, name string) (*sessions.Session, error) {
	return sessions.GetRegistry(r).Get(s, name)
}

func (s *deleterOnlyStore) New(_ *http.Request, name string) (*sessions.Session, error) {
	sess := sessions.NewSession(s, name)
	sess.Options = &sessions.Options{Path: "/", MaxAge: 3600}
	return sess, nil
}

func (s *deleterOnlyStore) Save(_ *http.Request, _ http.ResponseWriter, _ *sessions.Session) error {
	return nil
}

func (s *deleterOnlyStore) Delete(id string) {
	s.deleted = append(s.deleted, id)
}

type failingSaveStore struct {
	nilOptions bool
	saveCalls  int
}

func (s *failingSaveStore) Get(r *http.Request, name string) (*sessions.Session, error) {
	return sessions.GetRegistry(r).Get(s, name)
}

func (s *failingSaveStore) New(_ *http.Request, name string) (*sessions.Session, error) {
	sess := sessions.NewSession(s, name)
	sess.IsNew = true
	if !s.nilOptions {
		sess.Options = &sessions.Options{
			Path:     "/",
			MaxAge:   3600,
			Secure:   true,
			HttpOnly: true,
		}
	}
	return sess, nil
}

func (s *failingSaveStore) Save(_ *http.Request, _ http.ResponseWriter, _ *sessions.Session) error {
	s.saveCalls++
	return errors.New("save io failure")
}

type sessionParent struct {
	Component
	Session
	customStore sessions.Store
	opts        *sessions.Options
	onSaveError func(*echo.Context, error)
	skip        bool
}

func (this *sessionParent) SessionSkipper() echomw.Skipper {
	return func(_ *echo.Context) bool { return this.skip }
}

func (this *sessionParent) SessionStore() sessions.Store {
	return this.customStore
}

func (this *sessionParent) SessionConfig(cfg *SessionMiddlewareConfig) {
	if cfg.CookieName == "" {
		cfg.CookieName = "sid"
	}
	if this.opts != nil {
		cfg.Options = this.opts
	}
	if this.onSaveError != nil {
		cfg.OnSaveError = this.onSaveError
	}
}

type csrfParent struct {
	Component
	Csrf
	customToken string
}

func (this *csrfParent) CsrfSkipper() echomw.Skipper {
	return func(c *echo.Context) bool { return c.Request().URL.Path == "/skip" }
}

func (this *csrfParent) CsrfAllowSecFetchSite() func(*echo.Context) (bool, error) {
	return func(_ *echo.Context) (bool, error) { return true, nil }
}

func (this *csrfParent) CsrfGenerator() func() string {
	return func() string { return this.customToken }
}

func (this *csrfParent) CsrfErrorHandler() func(*echo.Context, error) error {
	return func(_ *echo.Context, err error) error { return err }
}

func (this *csrfParent) CsrfConfig(cfg *echomw.CSRFConfig) {
	cfg.CookieName = "_custom_csrf"
	// Clearing ContextKey must normalize back to Echo's default "csrf".
	cfg.ContextKey = ""
}

type basicAuthDefaultParent struct {
	Component
	BasicAuth
}

type basicAuthCustomParent struct {
	Component
	BasicAuth
}

func (this *basicAuthCustomParent) BasicAuthSkipper() echomw.Skipper {
	return func(c *echo.Context) bool { return c.Request().URL.Path == "/skip" }
}

func (this *basicAuthCustomParent) BasicAuthValidator() echomw.BasicAuthValidator {
	return func(_ *echo.Context, u, p string) (bool, error) {
		return u == "custom" && p == "pass", nil
	}
}

func (this *basicAuthCustomParent) BasicAuthConfig(cfg *echomw.BasicAuthConfig) {
	cfg.Realm = "CustomRealm"
}

type keyAuthParent struct {
	Component
	KeyAuth
}

func (this *keyAuthParent) KeyAuthSkipper() echomw.Skipper {
	return func(c *echo.Context) bool { return c.Request().URL.Path == "/skip" }
}

func (this *keyAuthParent) KeyAuthValidator() echomw.KeyAuthValidator {
	return func(_ *echo.Context, key string, _ echomw.ExtractorSource) (bool, error) {
		return subtle.ConstantTimeCompare([]byte(key), []byte("secret-key")) == 1, nil
	}
}

func (this *keyAuthParent) KeyAuthErrorHandler() echomw.KeyAuthErrorHandler {
	return func(_ *echo.Context, err error) error {
		return echo.NewHTTPError(http.StatusUnauthorized, err.Error())
	}
}

func (this *keyAuthParent) KeyAuthConfig(cfg *echomw.KeyAuthConfig) {
	cfg.AllowedCheckLimit = 2
}

var _ = Describe("Security-Integrated Echo Middlewares", func() {
	It("parses SameSite helper", func() {
		Expect(ParseSameSite("Strict")).To(Equal(http.SameSiteStrictMode))
	})

	It("configures and runs Session middleware with options, dirty auto-save, skip, and error cases", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{"gcInterval": "0s", "path": "/", "maxAge": 1800, "httpOnly": true, "sameSite": "Lax"},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"session": map[string]any{
						"store":             "memory:primary",
						"cookieName":        "",
						"cookieDomain":      "example.com",
						"cookiePath":        "/app",
						"cookieSameSite":    "Strict",
						"cookieMaxAge":      600,
						"cookieSecure":      true,
						"cookieHTTPOnly":    true,
						"cookiePartitioned": true,
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		overrideStore := memory.New(memory.MemoryConfig{})
		defer overrideStore.Close()
		AddBeamFor(&sessionParent{customStore: overrideStore})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*sessionParent]()
		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/set", func(c *echo.Context) error {
			sess, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			Expect(sess.Options.Path).To(Equal("/app"))
			Expect(sess.Options.Domain).To(Equal("example.com"))
			Expect(sess.Options.MaxAge).To(Equal(600))
			Expect(sess.Options.Secure).To(BeTrue())
			Expect(sess.Options.HttpOnly).To(BeTrue())
			Expect(sess.Options.Partitioned).To(BeTrue())
			Expect(sess.Options.SameSite).To(Equal(http.SameSiteStrictMode))
			sess.Values["k"] = "v"
			MarkSessionDirty(c)
			return c.String(http.StatusOK, "ok")
		})
		e.GET("/get", func(c *echo.Context) error {
			sess, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			return c.String(http.StatusOK, sess.Values["k"].(string))
		})
		e.GET("/unconfigured", func(c *echo.Context) error {
			_, err := SessionFromContext(c)
			return err
		})

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/set", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		cookies := rec.Result().Cookies()
		Expect(cookies).To(HaveLen(1))

		req2 := httptest.NewRequest(http.MethodGet, "/get", http.NoBody)
		req2.AddCookie(cookies[0])
		rec2 := httptest.NewRecorder()
		e.ServeHTTP(rec2, req2)
		Expect(rec2.Code).To(Equal(http.StatusOK))
		Expect(rec2.Body.String()).To(Equal("v"))

		// Skipped request leaves store unconfigured -> ErrSessionStoreNotConfigured.
		parent.skip = true
		recSkip := httptest.NewRecorder()
		e.ServeHTTP(recSkip, httptest.NewRequest(http.MethodGet, "/unconfigured", http.NoBody))
		Expect(recSkip.Code).To(Equal(http.StatusInternalServerError))

		// Failing store returns error from GetSession.
		eFail := echo.New()
		cFail := eFail.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		_, err := GetSession("sid", cFail)
		Expect(err).To(MatchError(ErrSessionStoreNotConfigured))
		parent.skip = false
		cFail.Set("_rays_echo_session_store", failingSessionStore{})
		_, err = GetSession("sid", cFail)
		Expect(err).To(HaveOccurred())
	})

	It("preserves unoverridden store options, applies options once per request, and surfaces save errors", func() {
		// Partial YAML override: only cookiePath is set; store's Secure/HttpOnly/MaxAge must survive.
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{"gcInterval": "0s", "path": "/", "maxAge": 3600, "secure": true, "httpOnly": true, "sameSite": "Lax"},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"session": map[string]any{
						"store":      "memory:primary",
						"cookieName": "sid",
						"cookiePath": "/only-path",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&sessionParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*sessionParent]()
		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/preserve", func(c *echo.Context) error {
			sess, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			Expect(sess.Options.Path).To(Equal("/only-path"))
			Expect(sess.Options.MaxAge).To(Equal(3600))
			Expect(sess.Options.Secure).To(BeTrue())
			Expect(sess.Options.HttpOnly).To(BeTrue())
			// Handler edits MaxAge on a new session; automatic save must NOT clobber it.
			sess.Options.MaxAge = 1234
			sess.Values["k"] = "v"
			MarkSessionDirty(c)
			return c.String(http.StatusOK, "ok")
		})

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/preserve", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		cookies := rec.Result().Cookies()
		Expect(cookies).To(HaveLen(1))
		Expect(cookies[0].Path).To(Equal("/only-path"))
		Expect(cookies[0].MaxAge).To(Equal(1234))
		Expect(cookies[0].Secure).To(BeTrue())
		Expect(cookies[0].HttpOnly).To(BeTrue())

		// Reissuing an existing session (IsNew == false) must still preserve server-level cookie overrides.
		e.GET("/reissue", func(c *echo.Context) error {
			sess, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			Expect(sess.IsNew).To(BeFalse())
			Expect(sess.Options.Path).To(Equal("/only-path"))
			Expect(sess.Options.Secure).To(BeTrue())
			sess.Values["k"] = "v2"
			MarkSessionDirty(c)
			return c.String(http.StatusOK, "reissued")
		})
		reqReissue := httptest.NewRequest(http.MethodGet, "/reissue", http.NoBody)
		reqReissue.AddCookie(cookies[0])
		recReissue := httptest.NewRecorder()
		e.ServeHTTP(recReissue, reqReissue)
		Expect(recReissue.Code).To(Equal(http.StatusOK))
		reissuedCookies := recReissue.Result().Cookies()
		Expect(reissuedCookies).To(HaveLen(1))
		Expect(reissuedCookies[0].Path).To(Equal("/only-path"))
		Expect(reissuedCookies[0].Secure).To(BeTrue())

		// Test explicit programmatic Options override + Save failure handling (OnSaveError, default logger, pre-commit return, GetSession error).
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{"gcInterval": "0s"},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"session": map[string]any{
						"cookieName": "sid",
						"cookiePath": "/nil-opts",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		saveStore := &failingSaveStore{nilOptions: true}
		var observedErr error
		AddBeamFor(&sessionParent{
			customStore: saveStore,
			onSaveError: func(_ *echo.Context, err error) {
				observedErr = err
			},
		})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		pSave := GetBeamScopedInstance[*sessionParent]()
		eSave := echo.New()
		var returnedMiddlewareErr error
		eSave.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				err := next(c)
				returnedMiddlewareErr = err
				return err
			}
		})
		eSave.Use(pSave.Handler())
		eSave.GET("/commit-fail", func(c *echo.Context) error {
			sess, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			Expect(sess.Options.Path).To(Equal("/nil-opts"))
			MarkSessionDirty(c)
			return c.String(http.StatusOK, "written")
		})
		eSave.GET("/precommit-fail", func(c *echo.Context) error {
			_, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			MarkSessionDirty(c)
			return nil
		})
		eSave.GET("/handler-err-save-fail", func(c *echo.Context) error {
			_, err := SessionFromContext(c)
			Expect(err).NotTo(HaveOccurred())
			MarkSessionDirty(c)
			return echo.NewHTTPError(http.StatusBadRequest, "bad request")
		})

		recCommit := httptest.NewRecorder()
		eSave.ServeHTTP(recCommit, httptest.NewRequest(http.MethodGet, "/commit-fail", http.NoBody))
		Expect(observedErr).To(MatchError(ContainSubstring("save io failure")))
		Expect(returnedMiddlewareErr).To(MatchError(ContainSubstring("save io failure")))
		Expect(saveStore.saveCalls).To(Equal(1))

		recPre := httptest.NewRecorder()
		eSave.ServeHTTP(recPre, httptest.NewRequest(http.MethodGet, "/precommit-fail", http.NoBody))
		Expect(recPre.Code).To(Equal(http.StatusInternalServerError))

		observedErr = nil
		recHandlerErr := httptest.NewRecorder()
		eSave.ServeHTTP(recHandlerErr, httptest.NewRequest(http.MethodGet, "/handler-err-save-fail", http.NoBody))
		Expect(recHandlerErr.Code).To(Equal(http.StatusBadRequest))
		Expect(observedErr).To(MatchError(ContainSubstring("save io failure")))
		Expect(saveStore.saveCalls).To(Equal(3))

		// Default logger path + GetSession failure in saveIfDirty + explicit programmatic Options override.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{"gcInterval": "0s"},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"session": map[string]any{"cookieName": "sid"},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())
		AddBeamFor(&sessionParent{
			customStore: failingSessionStore{},
			opts:        &sessions.Options{Path: "/explicit", MaxAge: 99},
		})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		pLog := GetBeamScopedInstance[*sessionParent]()
		eLog := echo.New()
		eLog.Use(pLog.Handler())
		eLog.GET("/get-fail", func(c *echo.Context) error {
			MarkSessionDirty(c)
			return c.String(http.StatusOK, "ok")
		})
		recLog := httptest.NewRecorder()
		eLog.ServeHTTP(recLog, httptest.NewRequest(http.MethodGet, "/get-fail", http.NoBody))
		Expect(recLog.Code).To(Equal(http.StatusOK))

		// Verify store default options remain untouched when neither Options nor OptionOverrides is set,
		// and explicit Options override applies via GetSession.
		memStore := memory.New(memory.MemoryConfig{})
		defer memStore.Close()
		cDefault := eLog.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cDefault.Set("_rays_echo_session_store", memStore)
		sDefault, err := GetSession("sid", cDefault)
		Expect(err).NotTo(HaveOccurred())
		Expect(sDefault.Options.Path).To(Equal("/"))
		// SaveSessionIfDirty defaults empty cookie name to "sessionid".
		MarkSessionDirty(cDefault)
		Expect(SaveSessionIfDirty(cDefault)).To(Succeed())

		cExplicit := eLog.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cExplicit.Set("_rays_echo_session_store", memStore)
		cExplicit.Set("_rays_echo_session_options", &sessions.Options{Path: "/explicit", MaxAge: 99})
		sExplicit, err := GetSession("sid", cExplicit)
		Expect(err).NotTo(HaveOccurred())
		Expect(sExplicit.Options.Path).To(Equal("/explicit"))
		Expect(sExplicit.Options.MaxAge).To(Equal(99))

		// Invalid store config propagates error through Session.PostConstruct.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{"gcInterval": "0s"},
				"invalid": map[string]any{"gcInterval": "0s", "sameSite": "None", "secure": false},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"session": map[string]any{"store": "memory:invalid"},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())
		AddBeamFor(&sessionParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())

		// PostConstruct rejects invalid cookie option overrides and invalid full Options across store types.
		for _, tc := range []struct {
			store sessions.Store
			opts  *sessions.Options
			yaml  map[string]any
		}{
			{
				store: sessions.NewCookieStore([]byte("0123456789abcdef0123456789abcdef")),
				yaml:  map[string]any{"cookieSameSite": "None", "cookieSecure": false},
			},
			{
				store: sessions.NewFilesystemStore(GinkgoT().TempDir(), []byte("0123456789abcdef0123456789abcdef")),
				yaml:  map[string]any{"cookiePartitioned": true, "cookieSecure": false},
			},
			{
				store: sessions.NewFilesystemStore(GinkgoT().TempDir(), []byte("0123456789abcdef0123456789abcdef")),
				yaml:  map[string]any{"cookieMaxAge": 0},
			},
			{
				store: func() sessions.Store {
					s := sessions.NewFilesystemStore(GinkgoT().TempDir(), []byte("0123456789abcdef0123456789abcdef"))
					s.Options.MaxAge = 0
					return s
				}(),
				yaml: map[string]any{"cookieName": "sid"},
			},
			{
				store: &deleterOnlyStore{},
				opts:  &sessions.Options{SameSite: http.SameSiteNoneMode, Secure: false},
				yaml:  map[string]any{"cookieName": "sid"},
			},
			{
				store: &deleterOnlyStore{},
				yaml:  map[string]any{"cookieSameSite": "None", "cookieSecure": false},
			},
		} {
			GetContainer().Reset()
			Expect(GetContainer().LoadConfigAt(map[string]any{
				"primary": "memory",
				"memory":  map[string]any{"primary": map[string]any{"gcInterval": "0s"}},
			}, "rays.echo.sessions")).NotTo(HaveOccurred())
			Expect(GetContainer().LoadConfigAt(map[string]any{
				"servers": map[string]any{"primary": map[string]any{"session": tc.yaml}},
			}, "rays.echo")).NotTo(HaveOccurred())
			AddBeamFor(&sessionParent{customStore: tc.store, opts: tc.opts})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(HaveOccurred())
		}

		// Custom store with partial override (e.g. SameSite=None without explicit cookieSecure)
		// must NOT be rejected at startup because its runtime default options may set Secure=true.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory":  map[string]any{"primary": map[string]any{"gcInterval": "0s"}},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{"primary": map[string]any{"session": map[string]any{"cookieSameSite": "None"}}},
		}, "rays.echo")).NotTo(HaveOccurred())
		AddBeamFor(&sessionParent{customStore: &deleterOnlyStore{}})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		// Runtime validation in SaveSessionIfDirty rejects invalid handler-mutated options,
		// and MarkSessionRotate works with custom Delete(string) stores as well as FilesystemStore.
		eRuntime := echo.New()
		delStore := &deleterOnlyStore{}
		cBadOpts := eRuntime.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cBadOpts.Set("_rays_echo_session_store", delStore)
		cBadOpts.Set("_rays_echo_session_cookie_name", "sid")
		sessBadOpts, err := GetSession("sid", cBadOpts)
		Expect(err).NotTo(HaveOccurred())
		sessBadOpts.Options.SameSite = http.SameSiteNoneMode
		sessBadOpts.Options.Secure = false
		MarkSessionDirty(cBadOpts)
		Expect(SaveSessionIfDirty(cBadOpts)).To(HaveOccurred())

		cDelRot := eRuntime.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cDelRot.Set("_rays_echo_session_store", delStore)
		cDelRot.Set("_rays_echo_session_cookie_name", "sid")
		MarkSessionRotate(cDelRot, "old-custom-id")
		Expect(SaveSessionIfDirty(cDelRot)).To(Succeed())
		Expect(delStore.deleted).To(Equal([]string{"old-custom-id"}))

		// MemoryStore uses RotateSave atomically, FilesystemStore uses retireOldSession fallback,
		// and IsCookieDecodeError distinguishes securecookie decode errors from other errors.
		rotMemStore := memory.New(memory.MemoryConfig{})
		defer rotMemStore.Close()
		cMemRot := eRuntime.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cMemRot.Set("_rays_echo_session_store", rotMemStore)
		cMemRot.Set("_rays_echo_session_cookie_name", "sid")
		MarkSessionRotate(cMemRot, "old-mem-id")
		Expect(SaveSessionIfDirty(cMemRot)).To(Succeed())

		rotFSStore := sessions.NewFilesystemStore(GinkgoT().TempDir(), []byte("0123456789abcdef0123456789abcdef"))
		cFSRot := eRuntime.NewContext(httptest.NewRequest(http.MethodGet, "/", http.NoBody), httptest.NewRecorder())
		cFSRot.Set("_rays_echo_session_store", rotFSStore)
		cFSRot.Set("_rays_echo_session_cookie_name", "sid")
		MarkSessionRotate(cFSRot, "old-fs-id")
		Expect(SaveSessionIfDirty(cFSRot)).To(Succeed())

		cookieStore := sessions.NewCookieStore([]byte("0123456789abcdef0123456789abcdef"))
		reqCorrupt := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqCorrupt.AddCookie(&http.Cookie{Name: "sid", Value: "corrupt"})
		_, decodeErr := cookieStore.Get(reqCorrupt, "sid")
		Expect(IsCookieDecodeError(decodeErr)).To(BeTrue())
		Expect(IsCookieDecodeError(errors.New("io error"))).To(BeFalse())
		Expect(IsRecoverableSessionReadError(decodeErr)).To(BeTrue())
		Expect(IsRecoverableSessionReadError(fs.ErrNotExist)).To(BeTrue())
		Expect(IsRecoverableSessionReadError(fs.ErrPermission)).To(BeFalse())

		// GetSession clears the retired ID when FilesystemStore reports fs.ErrNotExist.
		fsRec := httptest.NewRecorder()
		fsReq1 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sFS1, err := rotFSStore.Get(fsReq1, "sid")
		Expect(err).NotTo(HaveOccurred())
		sFS1.Values["k"] = "v"
		Expect(rotFSStore.Save(fsReq1, fsRec, sFS1)).NotTo(HaveOccurred())
		retiredFSCookie := fsRec.Result().Cookies()[0]
		sFS1.Options.MaxAge = -1
		Expect(rotFSStore.Save(fsReq1, httptest.NewRecorder(), sFS1)).NotTo(HaveOccurred())

		fsReq2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		fsReq2.AddCookie(retiredFSCookie)
		cMissingFS := eRuntime.NewContext(fsReq2, httptest.NewRecorder())
		cMissingFS.Set("_rays_echo_session_store", rotFSStore)
		cMissingFS.Set("_rays_echo_session_cookie_name", "sid")
		sMissing, mErr := GetSession("sid", cMissingFS)
		Expect(mErr).To(MatchError(fs.ErrNotExist))
		Expect(sMissing).NotTo(BeNil())
		Expect(sMissing.ID).To(BeEmpty())
		Expect(sMissing.IsNew).To(BeTrue())

		// Saving a replacement session assigns a new ID; a subsequent GetSession in the same
		// request must NOT clear that new ID even though Gorilla caches the initial fs.ErrNotExist.
		sMissing.Values["recovered"] = true
		MarkSessionDirty(cMissingFS)
		Expect(SaveSessionIfDirty(cMissingFS)).To(Succeed())
		Expect(sMissing.ID).NotTo(BeEmpty())
		newSavedID := sMissing.ID

		sMissingAgain, mErr2 := GetSession("sid", cMissingFS)
		Expect(mErr2).To(MatchError(fs.ErrNotExist))
		Expect(sMissingAgain.ID).To(Equal(newSavedID))
	})

	It("configures and runs Csrf middleware with all customizers", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					//nolint:gosec // Test fixture CSRF configuration.
					"csrf": map[string]any{
						"tokenLength":    32,
						"tokenLookup":    "header:X-CSRF-Token",
						"contextKey":     "custom_csrf",
						"cookieName":     "_csrf",
						"cookieDomain":   "",
						"cookiePath":     "/",
						"cookieMaxAge":   3600,
						"cookieSecure":   false,
						"cookieHTTPOnly": false,
						"cookieSameSite": "Lax",
						"trustedOrigins": []any{"https://example.com"},
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		//nolint:gosec // Test fixture CSRF token.
		AddBeamFor(&csrfParent{customToken: "fixed-csrf-token-value-1234567890"})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*csrfParent]()
		Expect(parent.ContextKey()).To(Equal("csrf"))

		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/token", func(c *echo.Context) error {
			return c.String(http.StatusOK, c.Get("csrf").(string))
		})
		e.POST("/submit", func(c *echo.Context) error {
			return c.String(http.StatusOK, "submitted")
		})
		e.POST("/skip", func(c *echo.Context) error {
			return c.String(http.StatusOK, "skipped")
		})

		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/token", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("fixed-csrf-token-value-1234567890"))
		csrfCookie := rec.Result().Cookies()[0]
		Expect(csrfCookie.Name).To(Equal("_custom_csrf"))

		// Valid POST with token + cookie.
		postReq := httptest.NewRequest(http.MethodPost, "/submit", http.NoBody)
		postReq.AddCookie(csrfCookie)
		postReq.Header.Set("X-CSRF-Token", "fixed-csrf-token-value-1234567890")
		postRec := httptest.NewRecorder()
		e.ServeHTTP(postRec, postReq)
		Expect(postRec.Code).To(Equal(http.StatusOK))

		// Invalid POST triggers error handler.
		badPost := httptest.NewRequest(http.MethodPost, "/submit", http.NoBody)
		badRec := httptest.NewRecorder()
		e.ServeHTTP(badRec, badPost)
		Expect(badRec.Code).To(Equal(http.StatusBadRequest))

		// Sec-Fetch-Site cross-site allowed by AllowSecFetchSiteFunc.
		crossReq := httptest.NewRequest(http.MethodPost, "/submit", http.NoBody)
		crossReq.AddCookie(csrfCookie)
		crossReq.Header.Set("X-CSRF-Token", "fixed-csrf-token-value-1234567890")
		crossReq.Header.Set("Sec-Fetch-Site", "cross-site")
		crossRec := httptest.NewRecorder()
		e.ServeHTTP(crossRec, crossReq)
		Expect(crossRec.Code).To(Equal(http.StatusOK))

		// Skipped POST bypasses CSRF.
		skipRec := httptest.NewRecorder()
		e.ServeHTTP(skipRec, httptest.NewRequest(http.MethodPost, "/skip", http.NoBody))
		Expect(skipRec.Code).To(Equal(http.StatusOK))
	})

	It("configures and runs BasicAuth with YAML users and custom interfaces", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"basicauth": map[string]any{
						"users": map[string]any{
							"alice": "secret",
							"ghost": nil,
						},
						"realm":             "",
						"allowedCheckLimit": 1,
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&basicAuthDefaultParent{})
		AddBeamFor(&basicAuthCustomParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		defParent := GetBeamScopedInstance[*basicAuthDefaultParent]()
		e := echo.New()
		e.Use(defParent.Handler())
		e.GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })

		// Valid YAML user.
		req := httptest.NewRequest(http.MethodGet, "/ok", http.NoBody)
		req.SetBasicAuth("alice", "secret")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusOK))

		// Wrong password.
		reqBadPass := httptest.NewRequest(http.MethodGet, "/ok", http.NoBody)
		reqBadPass.SetBasicAuth("alice", "wrong")
		recBadPass := httptest.NewRecorder()
		e.ServeHTTP(recBadPass, reqBadPass)
		Expect(recBadPass.Code).To(Equal(http.StatusUnauthorized))

		// Unknown / nil-password user.
		reqGhost := httptest.NewRequest(http.MethodGet, "/ok", http.NoBody)
		reqGhost.SetBasicAuth("ghost", "")
		recGhost := httptest.NewRecorder()
		e.ServeHTTP(recGhost, reqGhost)
		Expect(recGhost.Code).To(Equal(http.StatusUnauthorized))

		// Custom interfaces.
		custParent := GetBeamScopedInstance[*basicAuthCustomParent]()
		e2 := echo.New()
		e2.Use(custParent.Handler())
		e2.GET("/ok", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
		e2.GET("/skip", func(c *echo.Context) error { return c.String(http.StatusOK, "skip") })

		reqSkip := httptest.NewRequest(http.MethodGet, "/skip", http.NoBody)
		recSkip := httptest.NewRecorder()
		e2.ServeHTTP(recSkip, reqSkip)
		Expect(recSkip.Code).To(Equal(http.StatusOK))

		reqCust := httptest.NewRequest(http.MethodGet, "/ok", http.NoBody)
		reqCust.SetBasicAuth("custom", "pass")
		recCust := httptest.NewRecorder()
		e2.ServeHTTP(recCust, reqCust)
		Expect(recCust.Code).To(Equal(http.StatusOK))
	})

	It("configures and runs KeyAuth with all customizers", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"keyauth": map[string]any{
						"keyLookup":              "header:Authorization:Bearer ",
						"allowedCheckLimit":      1,
						"continueOnIgnoredError": false,
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&keyAuthParent{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		parent := GetBeamScopedInstance[*keyAuthParent]()
		e := echo.New()
		e.Use(parent.Handler())
		e.GET("/api", func(c *echo.Context) error { return c.String(http.StatusOK, "ok") })
		e.GET("/skip", func(c *echo.Context) error { return c.String(http.StatusOK, "skip") })

		req := httptest.NewRequest(http.MethodGet, "/api", http.NoBody)
		req.Header.Set("Authorization", "Bearer secret-key")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		Expect(rec.Code).To(Equal(http.StatusOK))

		recFail := httptest.NewRecorder()
		e.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "/api", http.NoBody))
		Expect(recFail.Code).To(Equal(http.StatusUnauthorized))

		recSkip := httptest.NewRecorder()
		e.ServeHTTP(recSkip, httptest.NewRequest(http.MethodGet, "/skip", http.NoBody))
		Expect(recSkip.Code).To(Equal(http.StatusOK))
	})
})
