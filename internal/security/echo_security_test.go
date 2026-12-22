package security_test

import (
	"crypto/tls"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gorilla/sessions"
	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/internal/security"
	"github.com/BeamFoundry/rays-echo/pkg/middleware"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type stubRenderer struct {
	lastData any
	lastView string
}

type brokenStore struct{}

func (brokenStore) Get(_ *http.Request, _ string) (*sessions.Session, error) {
	return nil, errors.New("backend unavailable")
}

func (brokenStore) New(_ *http.Request, _ string) (*sessions.Session, error) {
	return nil, errors.New("backend unavailable")
}

func (brokenStore) Save(_ *http.Request, _ http.ResponseWriter, _ *sessions.Session) error {
	return errors.New("backend unavailable")
}

type nonDecodeReadErrorStore struct {
	saveCalled bool
}

func (s *nonDecodeReadErrorStore) Get(_ *http.Request, name string) (*sessions.Session, error) {
	sess := sessions.NewSession(s, name)
	sess.ID = "existing-id"
	return sess, &fs.PathError{Op: "open", Path: "/tmp/session", Err: fs.ErrPermission}
}

func (s *nonDecodeReadErrorStore) New(r *http.Request, name string) (*sessions.Session, error) {
	return s.Get(r, name)
}

func (s *nonDecodeReadErrorStore) Save(_ *http.Request, _ http.ResponseWriter, _ *sessions.Session) error {
	s.saveCalled = true
	return nil
}

func (r *stubRenderer) Render(_ *echo.Context, w io.Writer, name string, data any) error {
	r.lastView = name
	r.lastData = data
	_, err := io.WriteString(w, name)
	Expect(err).NotTo(HaveOccurred())
	return nil
}

var _ = Describe("EchoSecurityRouter and EchoSecurityHandler", func() {
	It("supports Group, Use, Get, Post, error reporting, and Write", func() {
		app := echo.New()
		router := EchoSecurityRouter{}.New(app)
		group := router.Group("/grp")
		Expect(group).NotTo(BeNil())

		var middlewareCalled bool
		router.Use(func(h SecurityHandler) error {
			middlewareCalled = true
			h.SetHeader("X-Sec", "1")
			return h.Next()
		})

		router.Get("/err", func(h SecurityHandler) error {
			err := DefaultSecurityFilterChainException{}.ReportError(NewError("IllegalArgumentError", "Invalid parameter"), http.StatusBadRequest)
			return err.Handle(h)
		})

		router.Post("/write", func(h SecurityHandler) error {
			Expect(h.Method()).To(Equal(http.MethodPost))
			Expect(h.Path()).To(Equal("/write"))
			Expect(h.Header("X-Req")).To(Equal("val"))
			Expect(h.FormValue("k")).To(Equal("v"))
			Expect(h.URL().String()).To(ContainSubstring("/write"))
			_, wErr := h.Write([]byte("hello"))
			Expect(wErr).NotTo(HaveOccurred())
			return h.Next() // nil next returns nil safely
		})

		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/err", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusBadRequest))
		Expect(middlewareCalled).To(BeTrue())
		Expect(rec.Header().Get("X-Sec")).To(Equal("1"))

		req := httptest.NewRequest(http.MethodPost, "/write", strings.NewReader("k=v"))
		req.Header.Set("Content-Type", echo.MIMEApplicationForm)
		req.Header.Set("X-Req", "val")
		rec2 := httptest.NewRecorder()
		app.ServeHTTP(rec2, req)
		Expect(rec2.Code).To(Equal(http.StatusOK))
		Expect(rec2.Body.String()).To(Equal("hello"))
	})

	It("handles TLSConnectionState, BindBody errors, RenderView CSRF propagation, and missing session store", func() {
		// Nil context TLSConnectionState returns nil.
		nilHandler := EchoSecurityHandler{}.New(nil, nil)
		Expect(nilHandler.TLSConnectionState()).To(BeNil())

		app := echo.New()
		renderer := &stubRenderer{}
		app.Renderer = renderer

		req := httptest.NewRequest(http.MethodPost, "http://example.com/test", strings.NewReader("{bad-json"))
		req.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
		rec := httptest.NewRecorder()
		c := app.NewContext(req, rec)
		h := EchoSecurityHandler{}.New(c, nil)

		Expect(h.TLSConnectionState()).NotTo(BeNil())
		Expect(h.TLSConnectionState().Version).To(Equal(uint16(tls.VersionTLS13)))

		// BindBody failure on invalid JSON.
		var target struct{ Name string }
		Expect(h.BindBody(&target)).To(HaveOccurred())

		// BindBody succeeds when no validator is registered.
		reqOK := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(`{"Name":"ok"}`))
		reqOK.Header.Set("Content-Type", echo.MIMEApplicationJSON)
		cOK := app.NewContext(reqOK, httptest.NewRecorder())
		Expect(EchoSecurityHandler{}.New(cOK, nil).BindBody(&target)).NotTo(HaveOccurred())
		Expect(target.Name).To(Equal("ok"))

		// Session helpers when no session store is configured are safe no-ops.
		Expect(h.SessionValue("k")).To(BeNil())
		h.SetSessionValue("k", "v")
		h.SessionRefresh()
		h.SessionReset()

		// SessionRefresh defers retirement until SaveSessionIfDirty runs (atomic RotateSave on MemoryStore).
		store := memory.New(memory.MemoryConfig{})
		defer store.Close()
		c.Set("_rays_echo_session_store", store)
		c.Set("_rays_echo_session_cookie_name", "sid")
		h.SetSessionValue("u", "alice")
		Expect(middleware.SaveSessionIfDirty(c)).To(Succeed())
		sess, err := middleware.SessionFromContext(c)
		Expect(err).NotTo(HaveOccurred())
		oldID := sess.ID
		Expect(oldID).NotTo(BeEmpty())
		h.SessionRefresh()
		Expect(sess.ID).To(BeEmpty())
		Expect(middleware.SaveSessionIfDirty(c)).To(Succeed())
		Expect(sess.ID).NotTo(Equal(oldID))

		// RenderView with Csrf in context: nil data, map without Csrf, and map with Csrf.
		c.Set("Csrf", "tok-abc")
		Expect(h.RenderView("v1", nil)).NotTo(HaveOccurred())
		Expect(renderer.lastData).To(Equal(map[string]any{"Csrf": "tok-abc"}))

		orig := map[string]any{"Title": "Login"}
		Expect(h.RenderView("v2", orig)).NotTo(HaveOccurred())
		Expect(renderer.lastData).To(Equal(map[string]any{"Title": "Login", "Csrf": "tok-abc"}))
		Expect(orig).NotTo(HaveKey("Csrf"))

		explicit := map[string]any{"Csrf": "keep"}
		Expect(h.RenderView("v3", explicit)).NotTo(HaveOccurred())
		Expect(renderer.lastData).To(Equal(map[string]any{"Csrf": "keep"}))
	})

	It("recovers from rejected cookies on session writes and aborts responses on unrecoverable store failures", func() {
		app := echo.New()
		app.Renderer = &stubRenderer{}

		// Corrupt cookie against CookieStore: Gorilla returns (freshSession, err).
		// EchoSecurityHandler must recover using the fresh session and replace the cookie on Redirect.
		cookieStore := sessions.NewCookieStore([]byte("0123456789abcdef0123456789abcdef"))
		req := httptest.NewRequest(http.MethodPost, "/login", http.NoBody)
		req.AddCookie(&http.Cookie{Name: "sid", Value: "corrupt-mac-value"})
		rec := httptest.NewRecorder()
		c := app.NewContext(req, rec)
		c.Set("_rays_echo_session_store", cookieStore)
		c.Set("_rays_echo_session_cookie_name", "sid")
		h := EchoSecurityHandler{}.New(c, nil)

		Expect(h.SessionValue("user")).To(BeNil())
		h.SetSessionValue("user", "alice")
		Expect(h.Redirect("/home", http.StatusFound)).To(Succeed())
		Expect(rec.Code).To(Equal(http.StatusFound))
		cookies := rec.Result().Cookies()
		Expect(cookies).To(HaveLen(1))
		Expect(cookies[0].Value).NotTo(Equal("corrupt-mac-value"))

		// Verify the replacement cookie decodes cleanly on the next request.
		reqNext := httptest.NewRequest(http.MethodGet, "/home", http.NoBody)
		reqNext.AddCookie(cookies[0])
		cNext := app.NewContext(reqNext, httptest.NewRecorder())
		cNext.Set("_rays_echo_session_store", cookieStore)
		cNext.Set("_rays_echo_session_cookie_name", "sid")
		Expect(EchoSecurityHandler{}.New(cNext, nil).SessionValue("user")).To(Equal("alice"))

		// Unrecoverable store failure (sess == nil) must NOT silently succeed:
		// Redirect, RenderView, and Write must abort with the store error before committing headers.
		for _, op := range []string{"redirect", "render", "write"} {
			recErr := httptest.NewRecorder()
			cErr := app.NewContext(httptest.NewRequest(http.MethodPost, "/login", http.NoBody), recErr)
			cErr.Set("_rays_echo_session_store", brokenStore{})
			cErr.Set("_rays_echo_session_cookie_name", "sid")
			hErr := EchoSecurityHandler{}.New(cErr, nil)
			hErr.SetSessionValue("user", "alice")

			switch op {
			case "redirect":
				Expect(hErr.Redirect("/home", http.StatusFound)).To(MatchError(ContainSubstring("backend unavailable")))
				Expect(recErr.Header().Get("Location")).To(BeEmpty())
			case "render":
				Expect(hErr.RenderView("v1", nil)).To(MatchError(ContainSubstring("backend unavailable")))
			case "write":
				_, wErr := hErr.Write([]byte("body"))
				Expect(wErr).To(MatchError(ContainSubstring("backend unavailable")))
			}
		}

		// Non-decode storage read error returning a non-nil empty session (like FilesystemStore
		// encountering fs.ErrPermission) must NOT overwrite stored session data.
		readErrStore := &nonDecodeReadErrorStore{}
		cReadErr := app.NewContext(httptest.NewRequest(http.MethodPost, "/login", http.NoBody), httptest.NewRecorder())
		cReadErr.Set("_rays_echo_session_store", readErrStore)
		cReadErr.Set("_rays_echo_session_cookie_name", "sid")
		hReadErr := EchoSecurityHandler{}.New(cReadErr, nil)
		Expect(hReadErr.SessionValue("user")).To(BeNil())
		hReadErr.SetSessionValue("user", "alice")
		Expect(hReadErr.Redirect("/home", http.StatusFound)).To(MatchError(fs.ErrPermission))
		Expect(readErrStore.saveCalled).To(BeFalse())

		// FilesystemStore SessionRefresh retires the old session file once the replacement is saved.
		fsStore := sessions.NewFilesystemStore(GinkgoT().TempDir(), []byte("0123456789abcdef0123456789abcdef"))
		recFS1 := httptest.NewRecorder()
		cFS1 := app.NewContext(httptest.NewRequest(http.MethodPost, "/login", http.NoBody), recFS1)
		cFS1.Set("_rays_echo_session_store", fsStore)
		cFS1.Set("_rays_echo_session_cookie_name", "sid")
		hFS1 := EchoSecurityHandler{}.New(cFS1, nil)
		hFS1.SetSessionValue("user", "alice")
		Expect(hFS1.Redirect("/home", http.StatusFound)).To(Succeed())
		oldFSCookie := recFS1.Result().Cookies()[0]

		reqFS2 := httptest.NewRequest(http.MethodPost, "/refresh", http.NoBody)
		reqFS2.AddCookie(oldFSCookie)
		recFS2 := httptest.NewRecorder()
		cFS2 := app.NewContext(reqFS2, recFS2)
		cFS2.Set("_rays_echo_session_store", fsStore)
		cFS2.Set("_rays_echo_session_cookie_name", "sid")
		hFS2 := EchoSecurityHandler{}.New(cFS2, nil)
		hFS2.SessionRefresh()
		Expect(hFS2.Redirect("/home", http.StatusFound)).To(Succeed())
		newFSCookie := recFS2.Result().Cookies()[0]
		Expect(newFSCookie.Value).NotTo(Equal(oldFSCookie.Value))

		// Old filesystem session cookie is retired (file deleted), while new cookie works.
		reqFSNew := httptest.NewRequest(http.MethodGet, "/home", http.NoBody)
		reqFSNew.AddCookie(newFSCookie)
		cFSNew := app.NewContext(reqFSNew, httptest.NewRecorder())
		cFSNew.Set("_rays_echo_session_store", fsStore)
		cFSNew.Set("_rays_echo_session_cookie_name", "sid")
		Expect(EchoSecurityHandler{}.New(cFSNew, nil).SessionValue("user")).To(Equal("alice"))

		reqFSOld := httptest.NewRequest(http.MethodGet, "/home", http.NoBody)
		reqFSOld.AddCookie(oldFSCookie)
		recFSOld := httptest.NewRecorder()
		cFSOld := app.NewContext(reqFSOld, recFSOld)
		cFSOld.Set("_rays_echo_session_store", fsStore)
		cFSOld.Set("_rays_echo_session_cookie_name", "sid")
		hFSOld := EchoSecurityHandler{}.New(cFSOld, nil)
		Expect(hFSOld.SessionValue("user")).To(BeNil())
		// A browser still carrying the retired FilesystemStore cookie (fs.ErrNotExist) must still
		// be able to sign in cleanly and receive a fresh session cookie.
		hFSOld.SetSessionValue("user", "bob")
		Expect(hFSOld.Redirect("/home", http.StatusFound)).To(Succeed())
		Expect(recFSOld.Code).To(Equal(http.StatusFound))
		freshCookies := recFSOld.Result().Cookies()
		Expect(freshCookies).To(HaveLen(1))
		Expect(freshCookies[0].Value).NotTo(Equal(oldFSCookie.Value))

		reqFSBob := httptest.NewRequest(http.MethodGet, "/home", http.NoBody)
		reqFSBob.AddCookie(freshCookies[0])
		cFSBob := app.NewContext(reqFSBob, httptest.NewRecorder())
		cFSBob.Set("_rays_echo_session_store", fsStore)
		cFSBob.Set("_rays_echo_session_cookie_name", "sid")
		Expect(EchoSecurityHandler{}.New(cFSBob, nil).SessionValue("user")).To(Equal("bob"))
	})
})
