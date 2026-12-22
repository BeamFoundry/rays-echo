package autoconfig_test

import (
	"reflect"
	"testing"

	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	"github.com/BeamFoundry/rays-echo/internal/controllers"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	_ "github.com/BeamFoundry/rays-web-security"
	. "github.com/BeamFoundry/rays-web-security/pkg/config"
	. "github.com/BeamFoundry/rays-web-security/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestAutoconfig(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Internal/Autoconfig Suite")
}

type TestNoOpMiddleware struct{}

func (this *TestNoOpMiddleware) Handler() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			return next(c)
		}
	}
}

type TestGlobalOnlyPathFilter struct {
	TestNoOpMiddleware
	EchoPathFilter
}

type TestMappedPathFilter struct {
	TestNoOpMiddleware
	EchoPathFilter
	RequestMapping `Path:"/status"`
}

type TestUnannotatedSecurityConfig struct {
	Configuration
}

func (this *TestUnannotatedSecurityConfig) HttpSecurity() *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AnyRequest().PermitAll().
		Build()
}

type TestEchoAnnotatedSecurityConfig struct {
	Configuration
}

func (this *TestEchoAnnotatedSecurityConfig) HttpSecurity(
	_ struct {
		EchoServer
	},
) *HttpSecurity {
	return (&HttpSecurityBuilder{}).
		AnyRequest().PermitAll().
		Build()
}

type TestPlainController struct {
	Controller
}

func (this *TestPlainController) Ping(
	_ struct {
		RequestMapping `Path:"/ping" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(200, "pong")
}

type TestProfiledEchoController struct {
	EchoController
	ConditionalOnProfile `Name:"echo"`
}

func (this *TestProfiledEchoController) Ping(
	_ struct {
		RequestMapping `Path:"/ping" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(200, "pong")
}

type TestSimulatedFiberEngineConfig struct {
	Configuration
}

func (this *TestSimulatedFiberEngineConfig) FiberEngine() SecurityEngine {
	return DefaultSecurityEngine{}.New("rays.fiber")
}

var _ = Describe("Echo Autoconfig", func() {
	Describe("Default YAML configuration", func() {
		It("embeds and loads default echo configuration from internal/autoconfig/config", func() {
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			addr, ok := GetContainer().ConfigValue("rays.echo.servers.primary.address")
			Expect(ok).To(BeTrue())
			Expect(addr).To(Equal(":1323"))

			primarySession, ok := GetContainer().ConfigValue("rays.echo.sessions.primary")
			Expect(ok).To(BeTrue())
			Expect(primarySession).To(Equal("memory"))
		})
	})

	Describe("EchoAutoConfiguration.SecurityEngine", func() {
		It("does not register SecurityEngine when only global filters and unannotated HttpSecurity exist", func() {
			AddBeamFor(&TestGlobalOnlyPathFilter{})
			AddBeamFor(&TestUnannotatedSecurityConfig{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			beams := GetContainer().FindBeams(reflect.TypeFor[SecurityEngine]())
			Expect(beams).To(BeEmpty())

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeFalse())
		})

		It("registers SecurityEngine when a plain Controller is registered", func() {
			AddBeamFor(&TestPlainController{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			engine := GetBeamDefaultInstance[SecurityEngine]()
			Expect(engine).NotTo(BeNil())
			Expect(engine.ServerPrefix()).To(Equal("rays.echo"))

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeTrue())
		})

		It("registers SecurityEngine when a path-mapped EchoPathFilter is registered", func() {
			AddBeamFor(&TestMappedPathFilter{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			engine := GetBeamDefaultInstance[SecurityEngine]()
			Expect(engine).NotTo(BeNil())
			Expect(engine.ServerPrefix()).To(Equal("rays.echo"))

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeTrue())
		})

		It("registers SecurityEngine and enables server when an EchoServer-annotated HttpSecurity is registered", func() {
			AddBeamFor(&TestEchoAnnotatedSecurityConfig{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			engine := GetBeamDefaultInstance[SecurityEngine]()
			Expect(engine).NotTo(BeNil())
			Expect(engine.ServerPrefix()).To(Equal("rays.echo"))

			chain := GetBeamDefaultInstance[SecurityFilterChain]()
			hasSec, err := chain.HasHttpSecurity("rays.echo.primary")
			Expect(err).NotTo(HaveOccurred())
			Expect(hasSec).To(BeTrue())

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeTrue())
		})

		It("does not register SecurityEngine or start a server when profile-gated controllers are inactive", func() {
			Expect(GetContainer().SetActiveProfiles([]string{"fiber"})).To(Succeed())
			AddBeamFor(&TestProfiledEchoController{})
			AddBeamFor(&TestGlobalOnlyPathFilter{})
			AddBeamFor(&TestUnannotatedSecurityConfig{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			beams := GetContainer().FindBeams(reflect.TypeFor[SecurityEngine]())
			Expect(beams).To(BeEmpty())

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeFalse())
		})

		It("registers SecurityEngine and starts the server when profile-gated controllers are active", func() {
			Expect(GetContainer().SetActiveProfiles([]string{"echo"})).To(Succeed())
			AddBeamFor(&TestProfiledEchoController{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			engine := GetBeamDefaultInstance[SecurityEngine]()
			Expect(engine).NotTo(BeNil())
			Expect(engine.ServerPrefix()).To(Equal("rays.echo"))

			provider := GetBeamScopedInstance[*controllers.DefaultEchoAppProvider]()
			Expect(provider.HasApp("primary")).To(BeTrue())
		})

		It("coexists with another SecurityEngine when HttpSecurity is annotated with EchoServer and rejects unannotated HttpSecurity", func() {
			AddBeamFor(&TestSimulatedFiberEngineConfig{})
			AddBeamFor(&TestEchoAnnotatedSecurityConfig{})
			GetContainer().EnableScanning()
			Expect(GetContainer().Initialize()).To(Succeed())

			chain := GetBeamDefaultInstance[SecurityFilterChain]()
			hasSec, err := chain.HasHttpSecurity("rays.echo.primary")
			Expect(err).NotTo(HaveOccurred())
			Expect(hasSec).To(BeTrue())

			// Now verify unannotated HttpSecurity fails fast when multiple engines are present.
			GetContainer().Reset()
			AddBeamFor(&TestSimulatedFiberEngineConfig{})
			AddBeamFor(&TestPlainController{})
			AddBeamFor(&TestUnannotatedSecurityConfig{})
			GetContainer().EnableScanning()
			err = GetContainer().Initialize()
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("AmbiguousSecurityServer"))
		})
	})
})
