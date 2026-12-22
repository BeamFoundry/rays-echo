package controllers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"

	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type tplController struct {
	EchoController
	RequestMapping `Path:"/tpl"`
}

func (this *tplController) Page(
	_ struct {
		RequestMapping `Path:"/page" Method:"GET"`
	},
	c *echo.Context,
) error {
	c.Set("Csrf", "csrf-xyz")
	return c.Render(http.StatusOK, "hello", map[string]any{"Name": "Echo"})
}

type secondaryTplController struct {
	EchoController
	EchoServer     `Name:"secondary"`
	RequestMapping `Path:"/tpl"`
}

func (this *secondaryTplController) Page(
	_ struct {
		RequestMapping `Path:"/page" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.Render(http.StatusOK, "hello", map[string]any{"Name": "Sec"})
}

type customRenderer struct {
	tag string
}

func (r *customRenderer) Render(_ *echo.Context, w io.Writer, name string, _ any) error {
	_, err := io.WriteString(w, r.tag+":"+name)
	Expect(err).NotTo(HaveOccurred())
	return nil
}

type customRendererConfig struct {
	Configuration
}

func (this *customRendererConfig) PrimaryRenderer() echo.Renderer {
	return &customRenderer{tag: "beam-primary"}
}

var _ = Describe("Echo Renderer Auto-Wiring", func() {
	It("prefers registered echo.Renderer Beams on primary and secondary servers", func() {
		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"secondary": map[string]any{"address": ":0"},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&customRendererConfig{})
		AddBeamFor(&tplController{})
		AddBeamFor(&secondaryTplController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*tplController]())
		Expect(err).NotTo(HaveOccurred())
		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tpl/page", http.NoBody))
		Expect(rec.Body.String()).To(Equal("beam-primary:hello"))

		secApp, err := provider.Provide(reflect.TypeFor[*secondaryTplController]())
		Expect(err).NotTo(HaveOccurred())
		rec2 := httptest.NewRecorder()
		secApp.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/tpl/page", http.NoBody))
		Expect(rec2.Body.String()).To(Equal("beam-primary:hello"))
	})
})
