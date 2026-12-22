package gorilla_test

import (
	"net/http"
	"net/http/httptest"
	"reflect"

	"github.com/gorilla/sessions"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/gorilla"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type testCookieOverride struct {
	Component
	seenInstance string
}

func (this *testCookieOverride) CookieStoreConfigOverride(instance string, cfg *gorilla.CookieStoreConfig) {
	this.seenInstance = instance
	cfg.Options.MaxAge = 7200
}

type testFilesystemOverride struct {
	Component
	dir          string
	seenInstance string
}

func (this *testFilesystemOverride) FilesystemStoreConfigOverride(instance string, cfg *gorilla.FilesystemStoreConfig) {
	this.seenInstance = instance
	cfg.Path = this.dir
	cfg.MaxLength = 8192
}

var _ = Describe("Gorilla Session Store Drivers", func() {
	It("configures CookieStore via YAML and CookieStoreConfigOverride", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "cookie",
			"cookie": map[string]any{
				"primary": map[string]any{
					"keyPairs":    []any{"0123456789abcdef0123456789abcdef"},
					"path":        "",
					"domain":      "",
					"maxAge":      1800,
					"secure":      false,
					"httpOnly":    true,
					"partitioned": false,
					"sameSite":    "Lax",
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())

		AddBeamFor(&testCookieOverride{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		store := GetBeamScopedInstance[sessions.Store]()
		cs, ok := store.(*sessions.CookieStore)
		Expect(ok).To(BeTrue())
		Expect(cs.Options.Path).To(Equal("/"))
		Expect(cs.Options.MaxAge).To(Equal(7200))

		override := GetBeamScopedInstance[*testCookieOverride]()
		Expect(override.seenInstance).To(Equal("primary"))

		// Round-trip save & read.
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess, err := store.Get(req, "sid")
		Expect(err).NotTo(HaveOccurred())
		sess.Values["role"] = "admin"
		rec := httptest.NewRecorder()
		Expect(store.Save(req, rec, sess)).NotTo(HaveOccurred())

		req2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		req2.AddCookie(rec.Result().Cookies()[0])
		sess2, err := store.Get(req2, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sess2.Values["role"]).To(Equal("admin"))

		// Unknown instance falls back to primary.
		cookieEngine := GetBeamScopedInstance[gorilla.CookieStoreConfigOverride]()
		Expect(cookieEngine).NotTo(BeNil())
		engines := GetContainer().FindBeams(reflect.TypeFor[SessionStoreEngine]())
		Expect(engines).NotTo(BeEmpty())
		for _, b := range engines {
			if b.Attributes()["Qualifier"] == "cookie" {
				eng := GetContainer().GetBeamDefaultInstance(b).Get().(SessionStoreEngine)
				secStore, sErr := eng.Store("secondary")
				Expect(sErr).NotTo(HaveOccurred())
				Expect(secStore).To(BeAssignableToTypeOf(&sessions.CookieStore{}))
			}
		}
	})

	It("configures FilesystemStore via YAML and FilesystemStoreConfigOverride", func() {
		dir := GinkgoT().TempDir()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "filesystem",
			"filesystem": map[string]any{
				"primary": map[string]any{
					"path":        "",
					"maxLength":   4096,
					"keyPairs":    []any{"0123456789abcdef0123456789abcdef"},
					"cookiePath":  "",
					"domain":      "",
					"maxAge":      1800,
					"secure":      false,
					"httpOnly":    true,
					"partitioned": false,
					"sameSite":    "Lax",
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())

		AddBeamFor(&testFilesystemOverride{dir: dir})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		store := GetBeamScopedInstance[sessions.Store]()
		fsStore, ok := store.(*sessions.FilesystemStore)
		Expect(ok).To(BeTrue())
		Expect(fsStore.Options.Path).To(Equal("/"))

		override := GetBeamScopedInstance[*testFilesystemOverride]()
		Expect(override.seenInstance).To(Equal("primary"))

		// Round-trip save & read.
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		sess, err := store.Get(req, "sid")
		Expect(err).NotTo(HaveOccurred())
		sess.Values["role"] = "user"
		rec := httptest.NewRecorder()
		Expect(store.Save(req, rec, sess)).NotTo(HaveOccurred())

		req2 := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		req2.AddCookie(rec.Result().Cookies()[0])
		sess2, err := store.Get(req2, "sid")
		Expect(err).NotTo(HaveOccurred())
		Expect(sess2.Values["role"]).To(Equal("user"))

		// Unknown instance falls back to primary.
		engines := GetContainer().FindBeams(reflect.TypeFor[SessionStoreEngine]())
		for _, b := range engines {
			if b.Attributes()["Qualifier"] == "filesystem" {
				eng := GetContainer().GetBeamDefaultInstance(b).Get().(SessionStoreEngine)
				secStore, sErr := eng.Store("secondary")
				Expect(sErr).NotTo(HaveOccurred())
				Expect(secStore).To(BeAssignableToTypeOf(&sessions.FilesystemStore{}))
			}
		}
	})

	It("rejects invalid cookie options on both CookieStore and FilesystemStore", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "cookie",
			"cookie": map[string]any{
				"primary": map[string]any{
					"keyPairs": []any{"0123456789abcdef0123456789abcdef"},
					"sameSite": "None",
					"secure":   false,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())

		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "filesystem",
			"filesystem": map[string]any{
				"primary": map[string]any{
					"keyPairs":    []any{"0123456789abcdef0123456789abcdef"},
					"partitioned": true,
					"secure":      false,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())

		// Negative maxLength and nonpositive maxAge are rejected, while maxLength: 0 (unlimited) with positive maxAge is accepted.
		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "filesystem",
			"filesystem": map[string]any{
				"primary": map[string]any{
					"keyPairs":  []any{"0123456789abcdef0123456789abcdef"},
					"maxAge":    1800,
					"maxLength": -1,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())

		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "filesystem",
			"filesystem": map[string]any{
				"primary": map[string]any{
					"keyPairs": []any{"0123456789abcdef0123456789abcdef"},
					"maxAge":   0,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(HaveOccurred())

		GetContainer().Reset()
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "filesystem",
			"filesystem": map[string]any{
				"primary": map[string]any{
					"path":      GinkgoT().TempDir(),
					"keyPairs":  []any{"0123456789abcdef0123456789abcdef"},
					"maxAge":    1800,
					"maxLength": 0,
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())
	})
})
