package memory_test

import (
	"encoding/gob"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"github.com/gorilla/sessions"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type testMemoryOverride struct {
	Component
	seenInstance string
}

func (this *testMemoryOverride) MemoryConfigOverride(instance string, cfg *memory.MemoryConfig) {
	this.seenInstance = instance
	cfg.GCInterval = 0
	cfg.Options.MaxAge = 3600
}

var _ = Describe("Memory Session Store", func() {
	It("parses SameSite values and validates cookie options", func() {
		Expect(memory.ParseSameSite("Default")).To(Equal(http.SameSiteDefaultMode))
		Expect(memory.ParseSameSite("Strict")).To(Equal(http.SameSiteStrictMode))
		Expect(memory.ParseSameSite("None")).To(Equal(http.SameSiteNoneMode))
		Expect(memory.ParseSameSite("Lax")).To(Equal(http.SameSiteLaxMode))
		Expect(memory.ParseSameSite("unknown")).To(Equal(http.SameSiteLaxMode))

		Expect(memory.ValidateCookieOptions(sessions.Options{SameSite: http.SameSiteLaxMode, Secure: false})).NotTo(HaveOccurred())
		Expect(memory.ValidateCookieOptions(sessions.Options{SameSite: http.SameSiteNoneMode, Secure: true})).NotTo(HaveOccurred())
		Expect(memory.ValidateCookieOptions(sessions.Options{Partitioned: true, Secure: true})).NotTo(HaveOccurred())
		Expect(memory.ValidateCookieOptions(sessions.Options{SameSite: http.SameSiteNoneMode, Secure: false})).To(HaveOccurred())
		Expect(memory.ValidateCookieOptions(sessions.Options{Partitioned: true, Secure: false})).To(HaveOccurred())
	})

	It("persists, retrieves, updates, and deletes sessions", func() {
		store := memory.New(memory.MemoryConfig{})
		defer store.Close()

		// Nil options fallback on MaxAge and Save/New.
		store.Options = nil
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess, err := store.Get(req, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sess.IsNew).To(BeTrue())

		sess.Options = nil
		sess.Values["user"] = "alice"
		rec := httptest.NewRecorder()
		Expect(store.Save(req, rec, sess)).NotTo(HaveOccurred())
		Expect(sess.IsNew).To(BeFalse())
		Expect(sess.ID).NotTo(BeEmpty())

		cookies := rec.Result().Cookies()
		Expect(cookies).To(HaveLen(1))
		Expect(cookies[0].Name).To(Equal("sid"))
		Expect(cookies[0].Value).To(Equal(sess.ID))

		// Subsequent request loads stored values.
		req2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		req2.AddCookie(cookies[0])
		sess2, err := store.Get(req2, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sess2.IsNew).To(BeFalse())
		Expect(sess2.Values["user"]).To(Equal("alice"))

		// Unknown cookie ID returns a fresh session.
		reqUnknown := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqUnknown.AddCookie(&http.Cookie{Name: "sid", Value: "does-not-exist"})
		sessUnknown, err := store.Get(reqUnknown, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessUnknown.IsNew).To(BeTrue())

		// MaxAge(0) sets browser-session cookie (no expiry).
		store.MaxAge(0)
		req3 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess3, err := store.Get(req3, "sid")
		Expect(err).NotTo(HaveOccurred())
		sess3.Values["k"] = "v"
		rec3 := httptest.NewRecorder()
		Expect(store.Save(req3, rec3, sess3)).NotTo(HaveOccurred())
		Expect(rec3.Result().Cookies()[0].MaxAge).To(Equal(0))

		// MaxAge < 0 deletes entry and writes deletion cookie.
		sess2.Options.MaxAge = -1
		recDel := httptest.NewRecorder()
		Expect(store.Save(req2, recDel, sess2)).NotTo(HaveOccurred())
		Expect(recDel.Result().Cookies()[0].MaxAge).To(Equal(-1))

		reqAfterDel := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqAfterDel.AddCookie(cookies[0])
		sessAfterDel, err := store.Get(reqAfterDel, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessAfterDel.IsNew).To(BeTrue())
	})

	It("expires sessions lazily and via background GC", func() {
		// Lazy expiry (GC disabled).
		lazyStore := memory.New(memory.MemoryConfig{
			GCInterval: 0,
			Options:    sessions.Options{Path: "/", MaxAge: 1},
		})
		defer lazyStore.Close()

		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess, err := lazyStore.Get(req, "sid")
		Expect(err).NotTo(HaveOccurred())
		sess.Values["k"] = "v"
		rec := httptest.NewRecorder()
		Expect(lazyStore.Save(req, rec, sess)).NotTo(HaveOccurred())
		cookie := rec.Result().Cookies()[0]

		Eventually(func() bool {
			r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
			r.AddCookie(cookie)
			s, gErr := lazyStore.Get(r, "sid")
			Expect(gErr).NotTo(HaveOccurred())
			return s.IsNew
		}, 3*time.Second, 100*time.Millisecond).Should(BeTrue())

		// Background GC sweep.
		gcStore := memory.New(memory.MemoryConfig{
			GCInterval: 50 * time.Millisecond,
			Options:    sessions.Options{Path: "/", MaxAge: 1},
		})
		defer gcStore.Close()

		reqGC := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessGC, err := gcStore.Get(reqGC, "sid")
		Expect(err).NotTo(HaveOccurred())
		sessGC.Values["k"] = "gc"
		recGC := httptest.NewRecorder()
		Expect(gcStore.Save(reqGC, recGC, sessGC)).NotTo(HaveOccurred())
		gcCookie := recGC.Result().Cookies()[0]

		time.Sleep(1200 * time.Millisecond)

		rCheck := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		rCheck.AddCookie(gcCookie)
		sCheck, err := gcStore.Get(rCheck, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sCheck.IsNew).To(BeTrue())
		// Close is idempotent.
		gcStore.Close()
		gcStore.Close()
	})

	It("is safe for concurrent access under the race detector", func() {
		store := memory.New(memory.DefaultMemoryConfig())
		defer store.Close()

		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				defer GinkgoRecover()
				req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
				s, err := store.Get(req, "sid")
				Expect(err).NotTo(HaveOccurred())
				s.Values["ok"] = true
				rec := httptest.NewRecorder()
				Expect(store.Save(req, rec, s)).NotTo(HaveOccurred())
				store.Delete(s.ID)
			})
		}
		wg.Wait()
	})

	It("wires MemoryAutoConfig with YAML properties, override, and Shutdown", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{
					"gcInterval":  "10s",
					"path":        "/app",
					"domain":      "example.com",
					"maxAge":      900,
					"secure":      true,
					"httpOnly":    true,
					"partitioned": false,
					"sameSite":    "Strict",
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())

		AddBeamFor(&testMemoryOverride{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		store := GetBeamScopedInstance[sessions.Store]()
		memStore, ok := store.(*memory.MemoryStore)
		Expect(ok).To(BeTrue())
		Expect(memStore.Options.Path).To(Equal("/app"))
		Expect(memStore.Options.Domain).To(Equal("example.com"))
		Expect(memStore.Options.MaxAge).To(Equal(3600))
		Expect(memStore.Options.SameSite).To(Equal(http.SameSiteStrictMode))

		override := GetBeamScopedInstance[*testMemoryOverride]()
		Expect(override.seenInstance).To(Equal("primary"))

		// Unknown instance falls back to primary.
		engine := GetBeamScopedInstance[SessionStoreEngine]()
		fallbackStore, err := engine.Store("custom")
		Expect(err).NotTo(HaveOccurred())
		Expect(fallbackStore).NotTo(BeNil())
		Expect(override.seenInstance).To(Equal("custom"))

		Expect(GetContainer().Shutdown()).NotTo(HaveOccurred())
	})

	It("detaches mutable session values on save and load, handles empty values and encode errors, and rejects invalid cookie options", func() {
		gob.Register(map[string]string{})

		store := memory.New(memory.MemoryConfig{})
		defer store.Close()

		// Empty session values round-trip cleanly.
		reqEmpty := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessEmpty, err := store.Get(reqEmpty, "sid")
		Expect(err).NotTo(HaveOccurred())
		recEmpty := httptest.NewRecorder()
		Expect(store.Save(reqEmpty, recEmpty, sessEmpty)).NotTo(HaveOccurred())

		reqEmpty2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqEmpty2.AddCookie(recEmpty.Result().Cookies()[0])
		loadedEmpty, err := store.Get(reqEmpty2, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(loadedEmpty.IsNew).To(BeFalse())
		Expect(loadedEmpty.Values).To(BeEmpty())

		// Detached nested maps on both Save and Load.
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess, err := store.Get(req, "sid")
		Expect(err).NotTo(HaveOccurred())
		profile := map[string]string{"name": "A"}
		sess.Values["profile"] = profile
		rec := httptest.NewRecorder()
		Expect(store.Save(req, rec, sess)).NotTo(HaveOccurred())
		// Mutating original map after Save must not affect stored state.
		profile["name"] = "mutated-after-save"

		cookie := rec.Result().Cookies()[0]
		reqLoad1 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqLoad1.AddCookie(cookie)
		sess1, err := store.Get(reqLoad1, "sid")
		Expect(err).NotTo(HaveOccurred())
		p1 := sess1.Values["profile"].(map[string]string)
		Expect(p1["name"]).To(Equal("A"))
		// Mutating loaded map must not affect another request's loaded copy.
		p1["name"] = "mutated-in-req1"

		reqLoad2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqLoad2.AddCookie(cookie)
		sess2, err := store.Get(reqLoad2, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sess2.Values["profile"].(map[string]string)["name"]).To(Equal("A"))

		// Unencodable value returns an error from Save.
		sessBad, err := store.Get(httptest.NewRequest(http.MethodGet, "/", http.NoBody), "sid")
		Expect(err).NotTo(HaveOccurred())
		sessBad.Values["fn"] = func() {}
		Expect(store.Save(req, httptest.NewRecorder(), sessBad)).To(HaveOccurred())

		// Saving a session snapshot whose entry was deleted (logout/rotation) must be rejected
		// instead of resurrecting the retired session ID.
		reqA := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqA.AddCookie(cookie)
		sessA, err := store.Get(reqA, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessA.IsNew).To(BeFalse())

		// Concurrent logout deletes the entry.
		store.Delete(sessA.ID)

		// Stale request attempts to save the retired session -> rejected with ErrSessionInvalidated.
		sessA.Values["stale"] = true
		Expect(store.Save(reqA, httptest.NewRecorder(), sessA)).To(MatchError(memory.ErrSessionInvalidated))

		// Subsequent lookup still sees a fresh session (entry was not resurrected).
		reqAfter := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqAfter.AddCookie(cookie)
		sessAfter, err := store.Get(reqAfter, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessAfter.IsNew).To(BeTrue())

		// Session entries are bound to the cookie name that saved them.
		reqBind := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessA2, err := store.Get(reqBind, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		sessA2.Values["secret"] = "only-for-a"
		recA2 := httptest.NewRecorder()
		Expect(store.Save(reqBind, recA2, sessA2)).NotTo(HaveOccurred())
		cookieA := recA2.Result().Cookies()[0]

		reqCross := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqCross.AddCookie(&http.Cookie{Name: "cookie_b", Value: cookieA.Value})
		sessB, err := store.Get(reqCross, "cookie_b")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessB.IsNew).To(BeTrue())
		Expect(sessB.Values).To(BeEmpty())

		// RotateSave: failed encoding preserves the predecessor entry; successful rotation atomically swaps.
		reqRotFail := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessRotFail, err := store.Get(reqRotFail, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		sessRotFail.Values["bad"] = func() {}
		Expect(store.RotateSave(reqRotFail, httptest.NewRecorder(), cookieA.Value, sessRotFail)).To(HaveOccurred())
		// Predecessor entry is still alive after failed RotateSave.
		reqCheckAlive := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqCheckAlive.AddCookie(cookieA)
		sessAlive, err := store.Get(reqCheckAlive, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessAlive.IsNew).To(BeFalse())
		Expect(sessAlive.Values["secret"]).To(Equal("only-for-a"))

		// Successful RotateSave atomically retires cookieA and saves replacement.
		reqRotOK := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessRotOK, err := store.Get(reqRotOK, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		sessRotOK.Values["secret"] = "rotated"
		recRotOK := httptest.NewRecorder()
		Expect(store.RotateSave(reqRotOK, recRotOK, cookieA.Value, sessRotOK)).NotTo(HaveOccurred())
		cookieRot := recRotOK.Result().Cookies()[0]
		Expect(cookieRot.Value).NotTo(Equal(cookieA.Value))

		reqOldCheck := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqOldCheck.AddCookie(cookieA)
		sessOldCheck, err := store.Get(reqOldCheck, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessOldCheck.IsNew).To(BeTrue())

		// RotateSave with MaxAge < 0 deletes rotateFromID too.
		reqRotDel := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessRotDel, err := store.Get(reqRotDel, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		sessRotDel.Options.MaxAge = -1
		Expect(store.RotateSave(reqRotDel, httptest.NewRecorder(), cookieRot.Value, sessRotDel)).NotTo(HaveOccurred())
		reqRotGone := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		reqRotGone.AddCookie(cookieRot)
		sessRotGone, err := store.Get(reqRotGone, "cookie_a")
		Expect(err).NotTo(HaveOccurred())
		Expect(sessRotGone.IsNew).To(BeTrue())

		// Saving a previously loaded session after its TTL expired deletes the expired entry and returns ErrSessionInvalidated.
		shortStore := memory.New(memory.MemoryConfig{GCInterval: 0, Options: sessions.Options{Path: "/", MaxAge: 1}})
		defer shortStore.Close()
		reqExp := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sessExp, err := shortStore.Get(reqExp, "sid")
		Expect(err).NotTo(HaveOccurred())
		sessExp.Values["k"] = "v"
		recExp := httptest.NewRecorder()
		Expect(shortStore.Save(reqExp, recExp, sessExp)).NotTo(HaveOccurred())
		time.Sleep(1100 * time.Millisecond)
		Expect(shortStore.Save(reqExp, httptest.NewRecorder(), sessExp)).To(MatchError(memory.ErrSessionInvalidated))

		// Invalid cookie options rejected by MemoryAutoConfig.
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{
					"gcInterval": "0s",
					"sameSite":   "None",
					"secure":     false,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())
	})
})
