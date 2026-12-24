// Package html provides an idiomatic Go html/template [echo.Renderer] supporting
// standard Go {{block}}/{{define}}/{{template}} layouts, multi-level nested layouts,
// partials, dynamic include/toHTML helpers, hot reloading, and Echo context key propagation.
package html

import (
	"bytes"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"text/template/parse"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays/pkg/lang"
)

// TemplateConfig is an optional interface a [core.Component] may implement to customize
// an auto-configured HTML template [*Engine].
//
// NOTE: Supports the [core.EchoServer] annotation to target a server other than "primary".
type TemplateConfig interface {
	TemplateConfig(engine *Engine)
}

type templateKey struct {
	key string
}

func (this templateKey) New(name string, layouts []string) templateKey {
	parts := make([]string, 0, 1+len(layouts))
	parts = append(parts, strconv.Itoa(len(name))+":"+name)
	for _, l := range layouts {
		parts = append(parts, strconv.Itoa(len(l))+":"+l)
	}
	this.key = strings.Join(parts, "|")
	return this
}

// Engine renders Go html/template views for Echo v5, implementing [echo.Renderer].
//
// Engine supports standard Go {{block}}/{{define}}/{{template}} layouts, nested layouts,
// partials, built-in `include` and `toHTML` functions, custom delimiters, hot reloading,
// and automatic propagation of configured [*echo.Context] keys into template map data.
type Engine struct {
	fsys           fs.FS
	funcMap        template.FuncMap
	sources        map[string]string
	defFiles       map[string]string
	templateMap    map[templateKey]*template.Template
	directory      string
	extension      string
	left           string
	right          string
	defaultLayouts []string
	contextKeys    []string
	mu             sync.RWMutex
	reload         bool
	verbose        bool
	loaded         bool
}

// New creates a new HTML template [*Engine] that loads templates from a local directory
// matching the given file extension (for example, ".html").
func New(directory, extension string) *Engine {
	return newEngine(directory, extension, nil)
}

// NewFS creates a new HTML template [*Engine] that loads templates from an [fs.FS]
// (such as an [embed.FS] or [os.DirFS]) matching the given file extension.
func NewFS(fsys fs.FS, extension string) *Engine {
	return newEngine(".", extension, fsys)
}

const (
	includeFuncName = "include"
	maxIncludeDepth = 64
)

var defaultIncludePlaceholder = func() string { return "" }

func newEngine(directory, extension string, fsys fs.FS) *Engine {
	engine := &Engine{
		directory:   directory,
		fsys:        fsys,
		extension:   extension,
		left:        "{{",
		right:       "}}",
		funcMap:     make(template.FuncMap),
		templateMap: map[templateKey]*template.Template{},
	}
	_ = defaultIncludePlaceholder()
	engine.funcMap["toHTML"] = func(s string) template.HTML {
		//nolint:gosec // Server-side rendered template output
		return template.HTML(s)
	}
	return engine
}

// Delims sets the template action delimiters and returns the receiver for chaining.
func (e *Engine) Delims(left, right string) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.left = left
	e.right = right
	clear(e.templateMap)
	e.loaded = false
	return e
}

// Reload enables or disables reloading templates from disk/FS on every render.
func (e *Engine) Reload(enabled bool) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reload = enabled
	return e
}

// Verbose enables or disables debug logging of parsed templates.
func (e *Engine) Verbose(enabled bool) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.verbose = enabled
	return e
}

// AddFunc registers a single template function by name and invalidates cached templates.
func (e *Engine) AddFunc(name string, fn any) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.funcMap[name] = fn
	clear(e.templateMap)
	return e
}

// AddFuncMap merges all functions from fm into the engine's template function map
// and invalidates cached templates.
func (e *Engine) AddFuncMap(fm map[string]any) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	maps.Copy(e.funcMap, fm)
	clear(e.templateMap)
	return e
}

// FuncMap returns a shallow copy of the engine's registered template functions.
func (e *Engine) FuncMap() map[string]any {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return maps.Clone(e.funcMap)
}

// SetDefaultLayouts configures the default layout and partial template names applied
// when [Engine.Render] is called via Echo's [echo.Context.Render].
func (e *Engine) SetDefaultLayouts(layouts ...string) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.defaultLayouts = append([]string(nil), layouts...)
	return e
}

// SetContextKeys configures [*echo.Context] keys (such as "Csrf") whose non-nil values
// are automatically copied into template map data when not already present.
func (e *Engine) SetContextKeys(keys ...string) *Engine {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.contextKeys = append([]string(nil), keys...)
	return e
}

func (e *Engine) sourceFS() fs.FS {
	if e.fsys != nil {
		return e.fsys
	}
	return os.DirFS(e.directory)
}

// Load parses all templates matching the configured extension into the engine.
// When Reload is false, subsequent calls after a successful Load are no-ops.
func (e *Engine) Load() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.loadLocked()
}

func (e *Engine) loadLocked() error {
	if e.loaded && !e.reload {
		return nil
	}

	return Try(func() {
		sources := map[string]string{}
		defFiles := map[string]string{}

		fsys := e.sourceFS()
		walkFn := func(filePath string, d fs.DirEntry, walkErr error) error {
			return Try(func() {
				RaiseErr(walkErr)

				if d.IsDir() {
					return
				}

				if len(e.extension) >= len(filePath) || !strings.HasSuffix(filePath, e.extension) {
					return
				}

				name := strings.TrimSuffix(path.Clean(filePath), e.extension)
				buf := RaiseVal(fs.ReadFile(fsys, filePath))
				content := string(buf)

				fileTpl := template.New(name).
					Delims(e.left, e.right).
					Funcs(template.FuncMap{includeFuncName: defaultIncludePlaceholder}).
					Funcs(e.funcMap)
				RaiseVal(fileTpl.Parse(content))

				sources[name] = content
				for _, defined := range fileTpl.Templates() {
					if _, exists := defFiles[defined.Name()]; exists && isEmptyTemplate(defined) {
						continue
					}
					defFiles[defined.Name()] = name
				}

				var logErr Error = NewError("Debug", "views: parsed template: "+name)
				if !e.verbose {
					logErr = &NilError{}
				}
				logErr.Log(slog.LevelInfo)
			})
		}

		RaiseErr(fs.WalkDir(fsys, ".", walkFn))
		for _, layName := range e.defaultLayouts {
			if layName == "" {
				break
			}
			if _, ok := defFiles[layName]; !ok {
				RaiseErr(fmt.Errorf("load: default layout %s does not exist", layName))
			}
		}
		e.sources = sources
		e.defFiles = defFiles
		e.templateMap = map[templateKey]*template.Template{}
		e.loaded = true
	})
}

func isEmptyTemplate(t *template.Template) bool {
	return t.Tree == nil || parse.IsEmptyTree(t.Tree.Root)
}

func (e *Engine) resolveSourceLocked(target string) (fileName, content string) {
	if content, ok := e.sources[target]; ok {
		return target, content
	}
	fileName = e.defFiles[target]
	return fileName, e.sources[fileName]
}

func (e *Engine) getTemplatesLocked(name string, layouts []string) (*template.Template, bool, error) {
	_, customInclude := e.funcMap[includeFuncName]
	index := templateKey{}.New(name, layouts)
	if !e.reload {
		if t, ok := e.templateMap[index]; ok {
			return t, customInclude, nil
		}
	}

	templates := template.New(e.directory)
	templates.Delims(e.left, e.right)
	templates.Funcs(template.FuncMap{includeFuncName: defaultIncludePlaceholder})
	templates.Funcs(e.funcMap)

	return templates, customInclude, Try(func() {
		for _, l := range layouts {
			fileName, content := e.resolveSourceLocked(l)
			RaiseVal(templates.New(fileName).Parse(content))
		}
		fileName, content := e.resolveSourceLocked(name)
		RaiseVal(templates.New(fileName).Parse(content))
		e.templateMap[index] = templates
	})
}

func (e *Engine) mergeContextData(c *echo.Context, data any) any {
	e.mu.RLock()
	keys := e.contextKeys
	e.mu.RUnlock()

	if c == nil || len(keys) == 0 {
		return data
	}

	var extras map[string]any
	for _, k := range keys {
		if val := c.Get(k); val != nil {
			if extras == nil {
				extras = make(map[string]any, len(keys))
			}
			extras[k] = val
		}
	}
	if len(extras) == 0 {
		return data
	}

	switch typed := data.(type) {
	case nil:
		return extras
	case map[string]any:
		if typed == nil {
			return extras
		}
		cloned := maps.Clone(typed)
		for k, v := range extras {
			if _, exists := cloned[k]; !exists {
				cloned[k] = v
			}
		}
		return cloned
	default:
		return data
	}
}

// Render renders the named template using the engine's configured default layouts,
// satisfying Echo v5's [echo.Renderer] interface.
func (e *Engine) Render(c *echo.Context, w io.Writer, name string, data any) error {
	e.mu.RLock()
	layouts := append([]string(nil), e.defaultLayouts...)
	e.mu.RUnlock()
	return e.RenderWithLayouts(c, w, name, data, layouts...)
}

// RenderWithLayouts renders the named template together with explicit layout and partial
// template names. Empty strings terminate the layout list.
func (e *Engine) RenderWithLayouts(c *echo.Context, w io.Writer, name string, data any, layout ...string) error {
	return Try(func() {
		templates, customInclude := func() (*template.Template, bool) {
			e.mu.Lock()
			defer e.mu.Unlock()

			if !e.loaded || e.reload {
				RaiseErr(e.loadLocked())
			}

			if _, ok := e.defFiles[name]; !ok {
				RaiseErr(fmt.Errorf("render: template %s does not exist", name))
			}

			layouts := make([]string, 0, len(layout))
			for _, layName := range layout {
				if layName == "" {
					break
				}
				if _, ok := e.defFiles[layName]; !ok {
					RaiseErr(fmt.Errorf("render: layout %s does not exist", layName))
				}
				layouts = append(layouts, layName)
			}

			tpls, hasCustomInclude, err := e.getTemplatesLocked(name, layouts)
			RaiseErr(err)
			return tpls, hasCustomInclude
		}()

		execTemplates := RaiseVal(templates.Clone())
		if !customInclude {
			depth := 0
			execTemplates.Funcs(template.FuncMap{
				includeFuncName: func(tplName string, tplData any) (template.HTML, error) {
					if depth >= maxIncludeDepth {
						return "", fmt.Errorf("render: include depth exceeded maximum (%d)", maxIncludeDepth)
					}
					depth++
					defer func() { depth-- }()
					var tmpl template.HTML
					return tmpl, Try(func() {
						buf := bytes.NewBuffer(nil)
						RaiseErr(execTemplates.ExecuteTemplate(buf, tplName, tplData))
						//nolint:gosec // Server-side rendered template output
						tmpl = template.HTML(buf.String())
					})
				},
			})
		}

		binding := e.mergeContextData(c, data)
		RaiseErr(execTemplates.Lookup(name).Execute(w, binding))
	})
}
