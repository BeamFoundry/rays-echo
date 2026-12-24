package controllers_test

import (
	"embed"
	htmltpl "html/template"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"

	"github.com/labstack/echo/v5"

	_ "github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/template/html"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/i18n"
	. "github.com/BeamFoundry/rays/pkg/i18n/locales"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/testing"
	. "github.com/BeamFoundry/rays/pkg/web"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

//go:embed testdata
var embeddedTplFS embed.FS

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

type embeddedFSProvider struct {
	Component
}

func (this *embeddedFSProvider) TemplateFS() fs.FS {
	sub, err := fs.Sub(embeddedTplFS, "testdata")
	Expect(err).NotTo(HaveOccurred())
	return sub
}

type customTemplateConfig struct {
	Component
	called bool
}

func (this *customTemplateConfig) TemplateConfig(engine *html.Engine) {
	this.called = true
	engine.AddFunc("exclaim", func(s string) string { return s + "!" })
}

type localeFuncMapConfig struct {
	Configuration
	holder *ThreadLocaleContextHolder
	src    *DefaultMessageSource
}

func (this localeFuncMapConfig) New() *localeFuncMapConfig {
	this.holder = ThreadLocaleContextHolder{}.New(Locales.EN)
	this.src = DefaultMessageSource{}.New(Locales.EN)
	return &this
}

func (this *localeFuncMapConfig) PostConstruct() Error {
	if err := this.src.DefaultMessageBundle().AddTranslation("greeting", "Welcome"); err != nil {
		return NewErrorFrom(err)
	}
	return nil
}

func (this *localeFuncMapConfig) LocaleFuncMap() FuncMapper {
	return LocaleFuncMap{}.New(this.holder, this.src)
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

type explicitEchoRendererConfig struct {
	Component
}

func (this *explicitEchoRendererConfig) EchoConfig(cfg *echo.Config) {
	cfg.Renderer = &customRenderer{tag: "echo-config"}
}

type customFuncMapper struct {
	Component
}

func (this *customFuncMapper) FuncMap() htmltpl.FuncMap {
	return htmltpl.FuncMap{
		"greet": func(s string) string { return "Hi " + s },
	}
}

type secondFuncMapper struct {
	Component
}

func (this *secondFuncMapper) FuncMap() htmltpl.FuncMap {
	return htmltpl.FuncMap{
		"wrap": func(s string) string { return "[" + s + "]" },
	}
}

var _ = Describe("Echo Template Configuration Auto-Wiring", func() {
	It("auto-configures HTML engine from YAML directory settings", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "layout.html"), []byte(`<main>[[block "body" .]][[end]]</main>`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "hello.html"), []byte(`[[define "body"]][[wrap (greet .Name)]]|[[.Csrf]][[end]][[template "layout" .]]`), 0o600)).NotTo(HaveOccurred())

		Expect(GetContainer().LoadConfigAt(map[string]any{
			"servers": map[string]any{
				"primary": map[string]any{
					"template": map[string]any{
						"enabled":     true,
						"directory":   dir,
						"extension":   ".html",
						"layouts":     []any{"layout"},
						"leftDelim":   "[[",
						"rightDelim":  "]]",
						"reload":      true,
						"contextKeys": []any{"Csrf"},
					},
				},
				"secondary": map[string]any{
					"address": ":0",
					"template": map[string]any{
						"enabled":   true,
						"directory": "",
						"extension": "",
					},
				},
			},
		}, "rays.echo")).NotTo(HaveOccurred())

		AddBeamFor(&tplController{})
		AddBeamFor(&secondaryTplController{})
		AddBeamFor(&customFuncMapper{})
		AddBeamFor(&secondFuncMapper{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*tplController]())
		Expect(err).NotTo(HaveOccurred())

		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tpl/page", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal(`<main>[Hi Echo]|csrf-xyz</main>`))

		// Secondary server defaults empty directory/extension cleanly.
		secApp, err := provider.Provide(reflect.TypeFor[*secondaryTplController]())
		Expect(err).NotTo(HaveOccurred())
		Expect(secApp.Renderer).NotTo(BeNil())
	})

	It("wires EchoTemplateFS, html.TemplateConfig, and web.LocaleFuncMap automatically", func() {
		AddBeamFor(&embeddedFSProvider{})
		AddBeamFor(&customTemplateConfig{})
		AddBeamFor(&localeFuncMapConfig{})
		AddBeamFor(&tplController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		tplCfg := GetBeamScopedInstance[*customTemplateConfig]()
		Expect(tplCfg.called).To(BeTrue())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*tplController]())
		Expect(err).NotTo(HaveOccurred())

		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tpl/page", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal(`Welcome Echo!`))
	})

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

	It("skips auto-configured renderer and TemplateConfig when EchoConfig sets Renderer explicitly", func() {
		AddBeamFor(&explicitEchoRendererConfig{})
		AddBeamFor(&embeddedFSProvider{})
		AddBeamFor(&customTemplateConfig{})
		AddBeamFor(&tplController{})
		GetContainer().EnableScanning()
		Expect(GetContainer().Initialize()).To(Succeed())

		tplCfg := GetBeamScopedInstance[*customTemplateConfig]()
		Expect(tplCfg.called).To(BeFalse())

		provider := GetBeamScopedInstance[EchoAppProvider]()
		app, err := provider.Provide(reflect.TypeFor[*tplController]())
		Expect(err).NotTo(HaveOccurred())

		rec := httptest.NewRecorder()
		app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/tpl/page", http.NoBody))
		Expect(rec.Code).To(Equal(http.StatusOK))
		Expect(rec.Body.String()).To(Equal("echo-config:hello"))
	})
})
