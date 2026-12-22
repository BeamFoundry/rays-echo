package middleware_test

import (
	"testing"

	. "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = BeforeEach(func() {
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
	}, "rays.echo.sessions")).NotTo(HaveOccurred())
})

func TestMiddleware(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Middleware Suite")
}
