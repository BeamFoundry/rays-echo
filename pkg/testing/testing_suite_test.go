package testing_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/testing"
	_ "github.com/BeamFoundry/rays/pkg/testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestTestingPkg(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Rays-Echo/Testing Suite")
}

var _ = Describe("Echo TestClient & Fixtures", func() {
	It("tracks cookies across GET and POST requests and handles cookie deletion/removal", func() {
		e := echo.New()
		e.GET("/set", func(c *echo.Context) error {
			c.SetCookie(&http.Cookie{Name: "sid", Value: "abc", Path: "/"})
			return c.String(http.StatusOK, c.Request().Header.Get("X-Test"))
		})
		e.POST("/echo", func(c *echo.Context) error {
			cookie, err := c.Cookie("sid")
			Expect(err).NotTo(HaveOccurred())
			return c.String(http.StatusOK, cookie.Value+":"+c.FormValue("name")+":"+c.Request().Header.Get("X-Post"))
		})
		e.GET("/clear", func(c *echo.Context) error {
			c.SetCookie(&http.Cookie{Name: "sid", Value: "", Path: "/", MaxAge: -1})
			return c.NoContent(http.StatusOK)
		})

		client := TestClient{}.New(e)
		Expect(client.GetCookieValue("missing")).To(BeEmpty())

		resp := client.GET("/set", func(req *http.Request) {
			req.Header.Set("X-Test", "hello")
		})
		Expect(resp.StatusCode).To(Equal(http.StatusOK))
		Expect(client.GetCookieValue("sid")).To(Equal("abc"))

		respPost := client.POST("/echo", url.Values{"name": {"alice"}}, func(req *http.Request) {
			req.Header.Set("X-Post", "yes")
		})
		Expect(respPost.StatusCode).To(Equal(http.StatusOK))

		client.CookieJar().RemoveCookie("nonexistent")
		respClear := client.GET("/clear")
		Expect(respClear.StatusCode).To(Equal(http.StatusOK))
		Expect(client.GetCookieValue("sid")).To(BeEmpty())

		// Exercise security test fixture helpers.
		customizer := &TestSecurityAppConfigCustomizer{}
		Expect(customizer.TemplateFS()).NotTo(BeNil())
		cfg := &echo.Config{}
		customizer.EchoConfig(cfg)
		Expect(cfg.Renderer).NotTo(BeNil())

		handlers := &TestSecurityAppHandlers{}
		Expect(handlers.RequestLoggerSkipper()(nil)).To(BeTrue())
	})
})
