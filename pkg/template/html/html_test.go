package html_test

import (
	"bytes"
	"embed"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/template/html"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

//go:embed views
var embeddedViews embed.FS

const (
	admin         = "admin"
	complexExpect = `<!DOCTYPE html><html><head><title>Main</title></head><body><h2>Header</h2><h1>Hello, World!</h1><h2>Footer</h2></body></html>`
)

func trim(str string) string {
	trimmed := strings.TrimSpace(regexp.MustCompile(`\s+`).ReplaceAllString(str, " "))
	trimmed = strings.ReplaceAll(trimmed, " <", "<")
	trimmed = strings.ReplaceAll(trimmed, "> ", ">")
	return trimmed
}

var _ = Describe("HTML Template", func() {
	It("renders partials, single templates, and respects idempotent Load", func() {
		engine := New("./views", ".html").Verbose(true)
		engine.AddFunc("isAdmin", func(user string) bool {
			return user == admin
		})
		Expect(engine.Load()).NotTo(HaveOccurred())
		// Second Load call hits already-loaded fast path.
		Expect(engine.Load()).NotTo(HaveOccurred())

		var buf bytes.Buffer
		err := engine.RenderWithLayouts(nil, &buf, "index", map[string]any{
			"Title": "Hello, World!",
		}, "partials/header", "partials/footer")
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(`<h2>Header</h2><h1>Hello, World!</h1><h2>Footer</h2>`))

		buf.Reset()
		err = engine.Render(nil, &buf, "errors/404", map[string]any{
			"Error": "404 Not Found!",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(`<h1>404 Not Found!</h1>`))
	})

	It("supports AddFunc, AddFuncMap, and FuncMap", func() {
		dir := GinkgoT().TempDir()
		err := os.WriteFile(filepath.Join(dir, "func_map.html"), []byte(`<h2>{{lower .Var1}}</h2><p>{{upper .Var2}}</p>`), 0o600)
		Expect(err).NotTo(HaveOccurred())

		engine := New(dir, ".html")
		engine.AddFunc("isAdmin", func(user string) bool {
			return user == admin
		})
		engine.AddFuncMap(map[string]any{
			"lower": strings.ToLower,
			"upper": strings.ToUpper,
		})
		Expect(engine.Load()).NotTo(HaveOccurred())

		var buf bytes.Buffer
		err = engine.Render(nil, &buf, "func_map", map[string]any{
			"Var1": "LOwEr",
			"Var2": "upPEr",
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(`<h2>lower</h2><p>UPPER</p>`))

		fm := engine.FuncMap()
		Expect(fm).To(HaveKey("isAdmin"))
		Expect(fm).To(HaveKey("lower"))
		Expect(fm).To(HaveKey("upper"))
	})

	It("renders default layouts, empty layout terminator, cached multi-render, and nested layouts", func() {
		engine := New("./views", ".html").SetDefaultLayouts("layouts/main", "partials/header", "partials/footer")
		engine.AddFunc("isAdmin", func(user string) bool {
			return user == admin
		})

		// First Render triggers automatic Load, second Render hits templateMap cache.
		for range 2 {
			var buf bytes.Buffer
			err := engine.Render(nil, &buf, "index", map[string]any{
				"Title":    "Hello, World!",
				"Template": "layouts/main",
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(trim(buf.String())).To(Equal(complexExpect))
		}

		// Empty layout name terminates layout list.
		var buf bytes.Buffer
		err := engine.RenderWithLayouts(nil, &buf, "index", map[string]any{
			"Title": "Hello, World!",
		}, "partials/header", "partials/footer", "")
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(`<h2>Header</h2><h1>Hello, World!</h1><h2>Footer</h2>`))

		// Multi-level nested layouts.
		buf.Reset()
		err = engine.RenderWithLayouts(nil, &buf, "index", map[string]any{
			"Title":    "Hello, World!",
			"Template": "layouts/nested/main",
		}, "layouts/nested/main", "layouts/nested/base", "partials/header", "partials/footer")
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(complexExpect))
	})

	It("renders from embed.FS via NewFS and supports custom Delims", func() {
		sub, err := fs.Sub(embeddedViews, "views")
		Expect(err).NotTo(HaveOccurred())

		engine := NewFS(sub, ".html")
		engine.AddFunc("isAdmin", func(user string) bool {
			return user == admin
		})
		Expect(engine.Load()).NotTo(HaveOccurred())

		var buf bytes.Buffer
		err = engine.RenderWithLayouts(nil, &buf, "index", map[string]any{
			"Title":    "Hello, World!",
			"Template": "layouts/main",
		}, "layouts/main", "partials/header", "partials/footer")
		Expect(err).NotTo(HaveOccurred())
		Expect(trim(buf.String())).To(Equal(complexExpect))

		// Custom delimiters.
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "custom.html"), []byte(`<span>[[.Name]]</span>`), 0o600)).NotTo(HaveOccurred())
		customEngine := New(dir, ".html").Delims("[[", "]]")
		buf.Reset()
		Expect(customEngine.Render(nil, &buf, "custom", map[string]any{"Name": "Echo"})).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal(`<span>Echo</span>`))
	})

	It("supports hot Reload without caching stale output", func() {
		dir := GinkgoT().TempDir()
		tplPath := filepath.Join(dir, "reload.html")
		Expect(os.WriteFile(tplPath, []byte("before reload"), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html").Reload(true)
		var buf bytes.Buffer
		Expect(engine.Render(nil, &buf, "reload", nil)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("before reload"))

		Expect(os.WriteFile(tplPath, []byte("after reload"), 0o600)).NotTo(HaveOccurred())
		buf.Reset()
		Expect(engine.Render(nil, &buf, "reload", nil)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("after reload"))
	})

	It("propagates configured Echo context keys without mutating caller maps", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "ctx.html"), []byte(`{{.Csrf}}|{{.Title}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "struct.html"), []byte(`{{.Title}}`), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html").SetContextKeys("Csrf", "Missing")
		e := echo.New()
		e.Renderer = engine

		// Context with no matching keys returns data unchanged.
		req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		var buf bytes.Buffer
		Expect(engine.Render(c, &buf, "ctx", map[string]any{"Title": "NoKey"})).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("|NoKey"))

		// Context with Csrf populated.
		c.Set("Csrf", "tok-123")

		// nil data -> creates map with extras.
		buf.Reset()
		Expect(engine.Render(c, &buf, "ctx", nil)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("tok-123|"))

		// typed nil map[string]any -> returns extras without panicking.
		var typedNilMap map[string]any
		buf.Reset()
		Expect(engine.Render(c, &buf, "ctx", typedNilMap)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("tok-123|"))

		// map[string]any -> clones and fills missing keys without mutating caller.
		callerMap := map[string]any{"Title": "Hello"}
		buf.Reset()
		Expect(engine.Render(c, &buf, "ctx", callerMap)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("tok-123|Hello"))
		Expect(callerMap).NotTo(HaveKey("Csrf"))

		// map[string]any with existing key is preserved.
		buf.Reset()
		Expect(engine.Render(c, &buf, "ctx", map[string]any{"Title": "Keep", "Csrf": "explicit"})).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("explicit|Keep"))

		// Struct data -> passed through unchanged.
		buf.Reset()
		Expect(engine.Render(c, &buf, "struct", struct{ Title string }{Title: "StructTitle"})).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("StructTitle"))
	})

	It("returns errors for invalid directories, missing templates, missing layouts, and invalid syntax", func() {
		badDir := New("./does-not-exist", ".html")
		var buf bytes.Buffer
		Expect(badDir.Render(nil, &buf, "index", nil)).To(HaveOccurred())

		engine := New("./views", ".html")
		engine.AddFunc("isAdmin", func(user string) bool { return user == admin })
		Expect(engine.Render(nil, &buf, "missing", nil)).To(MatchError(ContainSubstring("does not exist")))
		Expect(engine.RenderWithLayouts(nil, &buf, "simple", nil, "layouts/missing")).To(MatchError(ContainSubstring("does not exist")))

		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "broken.html"), []byte(`{{if .X`), 0o600)).NotTo(HaveOccurred())
		broken := New(dir, ".html")
		Expect(broken.Load()).To(HaveOccurred())

		// Load validates configured default layouts and stops at empty terminators.
		validTerm := New("./views", ".html").SetDefaultLayouts("layouts/main", "", "layouts/ignored")
		validTerm.AddFunc("isAdmin", func(user string) bool { return user == admin })
		Expect(validTerm.Load()).NotTo(HaveOccurred())

		missingLayout := New("./views", ".html").SetDefaultLayouts("layouts/missing")
		missingLayout.AddFunc("isAdmin", func(user string) bool { return user == admin })
		Expect(missingLayout.Load()).To(MatchError(ContainSubstring("default layout layouts/missing does not exist")))
	})

	It("preserves layout order and avoids separator collisions in template cache keys", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "page.html"), []byte(`{{template "slot" .}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "layout_a.html"), []byte(`{{define "slot"}}A{{end}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "layout_b.html"), []byte(`{{define "slot"}}B{{end}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "a_b.html"), []byte(`combined`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "a.html"), []byte(`{{template "b" .}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "b.html"), []byte(`from-b`), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html")

		// Layout order [a, b] vs [b, a] must produce distinct cached templates (later define wins).
		var bufAB, bufBA bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufAB, "page", nil, "layout_a", "layout_b")).NotTo(HaveOccurred())
		Expect(bufAB.String()).To(Equal("B"))

		Expect(engine.RenderWithLayouts(nil, &bufBA, "page", nil, "layout_b", "layout_a")).NotTo(HaveOccurred())
		Expect(bufBA.String()).To(Equal("A"))

		// "a_b" without layouts must not collide with "a" + layout "b".
		var bufCombined, bufSplit bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufCombined, "a_b", nil)).NotTo(HaveOccurred())
		Expect(bufCombined.String()).To(Equal("combined"))

		Expect(engine.RenderWithLayouts(nil, &bufSplit, "a", nil, "b")).NotTo(HaveOccurred())
		Expect(bufSplit.String()).To(Equal("from-b"))
	})

	It("renders named {{define}} templates directly and as layouts while preserving layout order", func() {
		dir := GinkgoT().TempDir()
		Expect(os.MkdirAll(filepath.Join(dir, "components"), 0o750)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "components", "cards.html"), []byte(`{{define "card"}}<div class="card">{{.Title}}</div>{{end}}{{define "slotted"}}<article>{{template "slot" .}}</article>{{end}}`), 0o600)).NotTo(HaveOccurred())
		// A later whitespace/comment-only redefinition must not overwrite the existing "card" mapping.
		Expect(os.WriteFile(filepath.Join(dir, "components", "z_empty_redef.html"), []byte(`{{define "card"}}   {{/* empty override */}}   {{end}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "layout_a.html"), []byte(`{{define "slot"}}A:{{.Title}}{{end}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "layout_b.html"), []byte(`{{define "slot"}}B:{{.Title}}{{end}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "page.html"), []byte(`<section>{{template "card" .}}</section>`), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html")

		// Direct render of a named {{define "card"}} block inside components/cards.html.
		var bufCard bytes.Buffer
		Expect(engine.Render(nil, &bufCard, "card", map[string]any{"Title": "Hello"})).NotTo(HaveOccurred())
		Expect(bufCard.String()).To(Equal(`<div class="card">Hello</div>`))

		// Named {{define}} rendered with layouts in both orders.
		var bufAB, bufBA bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufAB, "slotted", map[string]any{"Title": "Hi"}, "layout_a", "layout_b")).NotTo(HaveOccurred())
		Expect(bufAB.String()).To(Equal(`<article>B:Hi</article>`))

		Expect(engine.RenderWithLayouts(nil, &bufBA, "slotted", map[string]any{"Title": "Hi"}, "layout_b", "layout_a")).NotTo(HaveOccurred())
		Expect(bufBA.String()).To(Equal(`<article>A:Hi</article>`))

		// Named {{define "card"}} passed as a layout/partial for a file view.
		var bufPage bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufPage, "page", map[string]any{"Title": "Nested"}, "card")).NotTo(HaveOccurred())
		Expect(bufPage.String()).To(Equal(`<section><div class="card">Nested</div></section>`))
	})

	It("allows callers to override built-in toHTML and include functions and invalidates cached templates", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "safe.html"), []byte(`{{toHTML .Raw}}|{{include .Frag .}}`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "frag.html"), []byte(`default-frag`), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html")

		// Warm the compiled template cache with default built-ins.
		var bufBefore bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufBefore, "safe", map[string]any{
			"Raw":  "<b>ok</b>",
			"Frag": "frag",
		}, "frag")).NotTo(HaveOccurred())
		Expect(bufBefore.String()).To(Equal(`<b>ok</b>|default-frag`))

		// Override toHTML via AddFunc and assert immediately that AddFunc cleared the cache.
		engine.AddFunc("toHTML", func(s string) string {
			return s
		})

		var bufAfterAddFunc bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufAfterAddFunc, "safe", map[string]any{
			"Raw":  "<script>alert(1)</script>",
			"Frag": "frag",
		}, "frag")).NotTo(HaveOccurred())
		Expect(bufAfterAddFunc.String()).To(Equal(`&lt;script&gt;alert(1)&lt;/script&gt;|default-frag`))

		// Override include via AddFuncMap and assert independently that AddFuncMap cleared the cache.
		engine.AddFuncMap(map[string]any{
			"include": func(name string, _ any) string {
				return "blocked:" + name
			},
		})

		var bufAfterAddFuncMap bytes.Buffer
		Expect(engine.RenderWithLayouts(nil, &bufAfterAddFuncMap, "safe", map[string]any{
			"Raw":  "<script>alert(1)</script>",
			"Frag": "frag",
		}, "frag")).NotTo(HaveOccurred())
		Expect(bufAfterAddFuncMap.String()).To(Equal(`&lt;script&gt;alert(1)&lt;/script&gt;|blocked:frag`))
	})

	It("releases the engine lock when FuncMap registration panics and bounds recursive includes", func() {
		dir := GinkgoT().TempDir()
		Expect(os.WriteFile(filepath.Join(dir, "ok.html"), []byte(`ok`), 0o600)).NotTo(HaveOccurred())
		Expect(os.WriteFile(filepath.Join(dir, "cycle.html"), []byte(`{{include "cycle" .}}`), 0o600)).NotTo(HaveOccurred())

		engine := New(dir, ".html")
		Expect(engine.Load()).NotTo(HaveOccurred())

		// Invalid FuncMap value triggers a panic inside templates.Funcs during cache-miss render;
		// the engine lock must be released so subsequent operations do not deadlock.
		engine.AddFunc("bad", 42)
		var buf bytes.Buffer
		Expect(engine.Render(nil, &buf, "ok", nil)).To(HaveOccurred())

		// Fix the bad function and verify the engine recovers cleanly without deadlocking.
		engine.AddFunc("bad", func() string { return "fixed" })
		buf.Reset()
		Expect(engine.Render(nil, &buf, "ok", nil)).NotTo(HaveOccurred())
		Expect(buf.String()).To(Equal("ok"))

		// Cyclic dynamic include returns a bounded depth error instead of overflowing the stack.
		buf.Reset()
		Expect(engine.Render(nil, &buf, "cycle", nil)).To(MatchError(ContainSubstring("include depth exceeded maximum")))
	})

	It("supports concurrent rendering safely under the race detector", func() {
		engine := New("./views", ".html").SetDefaultLayouts("layouts/main", "partials/header", "partials/footer")
		engine.AddFunc("isAdmin", func(user string) bool { return user == admin })
		Expect(engine.Load()).NotTo(HaveOccurred())

		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				defer GinkgoRecover()
				var buf bytes.Buffer
				err := engine.Render(nil, &buf, "index", map[string]any{
					"Title":    "Hello, World!",
					"Template": "layouts/main",
				})
				Expect(err).NotTo(HaveOccurred())
				Expect(trim(buf.String())).To(Equal(complexExpect))
			})
		}
		wg.Wait()
	})
})
