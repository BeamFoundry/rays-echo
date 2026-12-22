package internal_test

import (
	"github.com/gorilla/sessions"

	_ "github.com/BeamFoundry/rays"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	_ "github.com/BeamFoundry/rays-echo/pkg/sessions"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("SessionStoreProvider", func() {
	It("resolves default, driver-only, driver:instance, cached, and unknown store names", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"primary": "memory",
			"memory": map[string]any{
				"primary": map[string]any{
					"gcInterval": "0s",
					"path":       "/",
					"maxAge":     1800,
					"httpOnly":   true,
					"sameSite":   "Lax",
				},
			},
			"cookie": map[string]any{
				"primary": map[string]any{
					"keyPairs": []any{"0123456789abcdef0123456789abcdef"},
					"path":     "/",
					"maxAge":   1800,
					"httpOnly": true,
					"sameSite": "Lax",
				},
				"invalid": map[string]any{
					"keyPairs": []any{"0123456789abcdef0123456789abcdef"},
					"sameSite": "None",
					"secure":   false,
				},
			},
			"filesystem": map[string]any{
				"primary": map[string]any{
					"path":       GinkgoT().TempDir(),
					"maxLength":  4096,
					"keyPairs":   []any{"0123456789abcdef0123456789abcdef"},
					"cookiePath": "/",
					"maxAge":     1800,
					"httpOnly":   true,
					"sameSite":   "Lax",
				},
			},
		}, "rays.echo.sessions")).NotTo(HaveOccurred())

		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).NotTo(HaveOccurred())

		provider := GetBeamScopedInstance[SessionStoreProvider]()

		defaultStore, err := provider.Provide("default")
		Expect(err).NotTo(HaveOccurred())
		Expect(defaultStore).To(BeAssignableToTypeOf(&memory.MemoryStore{}))
		emptyStore, err := provider.Provide("")
		Expect(err).NotTo(HaveOccurred())
		Expect(emptyStore).To(BeIdenticalTo(defaultStore))

		// Driver aliases for the configured primary driver reuse the injected primary store.
		mem1, err := provider.Provide("memory")
		Expect(err).NotTo(HaveOccurred())
		mem2, err := provider.Provide("memory:primary")
		Expect(err).NotTo(HaveOccurred())
		Expect(mem1).To(BeIdenticalTo(defaultStore))
		Expect(mem2).To(BeIdenticalTo(defaultStore))

		// Distinct instance name allocates its own store instance.
		memSec, err := provider.Provide("memory:secondary")
		Expect(err).NotTo(HaveOccurred())
		Expect(memSec).NotTo(BeIdenticalTo(defaultStore))

		// Cookie and filesystem drivers resolve cleanly (including unknown instance fallback).
		cookieStore, err := provider.Provide("cookie:secondary")
		Expect(err).NotTo(HaveOccurred())
		Expect(cookieStore).To(BeAssignableToTypeOf(&sessions.CookieStore{}))

		fsStore, err := provider.Provide("filesystem:secondary")
		Expect(err).NotTo(HaveOccurred())
		Expect(fsStore).To(BeAssignableToTypeOf(&sessions.FilesystemStore{}))

		// Invalid driver instance propagates store validation error.
		_, err = provider.Provide("cookie:invalid")
		Expect(err).To(HaveOccurred())

		// Unknown driver returns an explicit UnknownSessionStore error instead of falling back to primary.
		_, err = provider.Provide("unknown:primary")
		Expect(err).To(MatchError(ContainSubstring("UnknownSessionStore")))

		Expect(GetContainer().Shutdown()).NotTo(HaveOccurred())
	})
})
