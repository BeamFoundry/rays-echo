package security_test

import (
	"crypto/tls"
	"errors"
	"io"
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

		// SessionRefresh with active MemoryStore deletes old ID.
		store := memory.New(memory.MemoryConfig{})
		defer store.Close()
		c.Set("_rays_echo_session_store", store)
		c.Set("_rays_echo_session_cookie_name", "sid")
		h.SetSessionValue("u", "alice")
		sess, err := middleware.SessionFromContext(c)
		Expect(err).NotTo(HaveOccurred())
		Expect(sess.Save(req, rec)).NotTo(HaveOccurred())
		oldID := sess.ID
		Expect(oldID).NotTo(BeEmpty())
		h.SessionRefresh()
		Expect(sess.ID).To(BeEmpty())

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
	})
})
