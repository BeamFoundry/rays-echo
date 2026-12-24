package controllers

import (
	"time"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/template/html"
	"github.com/BeamFoundry/rays-web-security/pkg/certs"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
	. "github.com/BeamFoundry/rays/pkg/web"
)

const errorHandlerContextKey = "_rays_echo_error_handler"

// EchoAppConfiguration binds `rays.echo.servers.<name>.config` YAML properties.
type EchoAppConfiguration struct {
	formParseMaxMemory              int64
	enablePathUnescapingStaticFiles bool
	noGroupAutoRegister404Routes    bool
}

// Config builds a base [echo.Config] from YAML properties.
func (this EchoAppConfiguration) Config() echo.Config {
	return echo.Config{
		FormParseMaxMemory:              this.formParseMaxMemory,
		EnablePathUnescapingStaticFiles: this.enablePathUnescapingStaticFiles,
		NoGroupAutoRegister404Routes:    this.noGroupAutoRegister404Routes,
	}
}

// EchoStartConfiguration binds `rays.echo.servers.<name>.start` YAML properties.
type EchoStartConfiguration struct {
	listenerNetwork string
	gracefulTimeout time.Duration
	hideBanner      bool
	hidePort        bool
}

// Config builds a base [echo.StartConfig] from YAML properties.
func (this EchoStartConfiguration) Config() echo.StartConfig {
	return echo.StartConfig{
		ListenerNetwork: this.listenerNetwork,
		GracefulTimeout: this.gracefulTimeout,
		HideBanner:      this.hideBanner,
		HidePort:        this.hidePort,
	}
}

// EchoTemplateConfiguration binds `rays.echo.servers.<name>.template` YAML properties.
type EchoTemplateConfiguration struct {
	directory   string
	extension   string
	leftDelim   string
	rightDelim  string
	layouts     []string
	contextKeys []string
	enabled     bool
	reload      bool
}

// EchoServerConfiguration groups per-server YAML properties under `rays.echo.servers.<name>`.
type EchoServerConfiguration struct {
	address  string
	start    EchoStartConfiguration
	template EchoTemplateConfiguration
	config   EchoAppConfiguration
}

// EchoServersConfigurationProperties binds the `rays.echo` configuration section.
type EchoServersConfigurationProperties struct {
	ConfigurationProperties `Name:"rays.echo"`
	servers                 map[string]EchoServerConfiguration
}

var _, _ = any(&EchoServersConfigurationProperties{}).(Stereotype)

// Exists reports whether a server named name is configured.
func (this *EchoServersConfigurationProperties) Exists(name string) bool {
	_, ok := this.servers[name]
	return ok
}

// Address returns the configured bind address for server name.
func (this *EchoServersConfigurationProperties) Address(name string) string {
	return this.servers[name].address
}

// Config returns the base [echo.Config] for server name.
func (this *EchoServersConfigurationProperties) Config(name string) echo.Config {
	return this.servers[name].config.Config()
}

// StartConfig returns the base [echo.StartConfig] for server name.
func (this *EchoServersConfigurationProperties) StartConfig(name string) echo.StartConfig {
	cfg := this.servers[name].start.Config()
	cfg.Address = this.Address(name)
	return cfg
}

// Template returns the template YAML configuration for server name.
func (this *EchoServersConfigurationProperties) Template(name string) EchoTemplateConfiguration {
	return this.servers[name].template
}

// EchoAppServerConfig resolves server configurations, customizers, validators, renderers,
// template engines, TLS providers, and controller-scoped error handler dispatch.
type EchoAppServerConfig struct {
	Component
	config           *EchoServersConfigurationProperties `@:"Inject"`
	configCustomizer map[string][]EchoConfig             `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	startCustomizer  map[string][]EchoStartConfig        `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	validators       map[string][]echo.Validator         `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	renderers        map[string][]echo.Renderer          `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	templateFS       map[string][]EchoTemplateFS         `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	templateConfigs  map[string][]html.TemplateConfig    `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	funcMappers      []FuncMapper                        `@:"Inject"`
}

var _, _ = any(&EchoAppServerConfig{}).(Stereotype)

// Exists reports whether a server configuration exists for name.
func (this *EchoAppServerConfig) Exists(name string) bool {
	return this.config.Exists(name)
}

// Address returns the configured address for server name.
func (this *EchoAppServerConfig) Address(name string) string {
	return this.config.Address(name)
}

// Config builds the fully wired [echo.Config] for server name, including validator,
// template renderer, user [EchoConfig] customizers, and 3-tier [EchoErrorHandler] dispatch.
func (this *EchoAppServerConfig) Config(name string) echo.Config {
	config := this.config.Config(name)

	config.Validator = this.resolveValidator(name)

	if apps, ok := this.configCustomizer[name]; ok {
		for _, app := range apps {
			app.EchoConfig(&config)
		}
	}

	if config.Renderer == nil {
		if r := this.resolveRenderer(name); r != nil {
			config.Renderer = r
		}
	}

	fallback := config.HTTPErrorHandler
	if fallback == nil {
		fallback = echo.DefaultHTTPErrorHandler(false)
	}
	config.HTTPErrorHandler = func(c *echo.Context, err error) {
		if handler, ok := c.Get(errorHandlerContextKey).(echo.HTTPErrorHandler); ok && handler != nil {
			handler(c, err)
			return
		}
		fallback(c, err)
	}
	return config
}

// StartConfig builds the [echo.StartConfig] for server name, applying optional
// [certs.ServerTLSProvider], [certs.ServerTLSCustomizer], and [EchoStartConfig] customizers.
func (this *EchoAppServerConfig) StartConfig(name string) echo.StartConfig {
	startCfg := this.config.StartConfig(name)
	startCfg.Address = this.Address(name)
	if customizers, ok := this.startCustomizer[name]; ok {
		var tlsConfigured bool
		for _, customizer := range customizers {
			if !tlsConfigured {
				if provider, ok := customizer.(certs.ServerTLSProvider); ok {
					tlsConfig := RaiseVal(provider.ProvideServerTLS())
					if tlsConfig != nil {
						startCfg.TLSConfig = tlsConfig
						if tlsCustomizer, ok := customizer.(certs.ServerTLSCustomizer); ok {
							RaiseErr(tlsCustomizer.CustomizeServerTLS(startCfg.TLSConfig))
						}
						tlsConfigured = true
					}
				}
			}
			customizer.EchoStartConfig(&startCfg)
		}
	}
	return startCfg
}

func (this *EchoAppServerConfig) resolveValidator(name string) echo.Validator {
	if vals := this.validators[name]; len(vals) > 0 {
		return vals[0]
	}
	if name != defaultServerName {
		if vals := this.validators[defaultServerName]; len(vals) > 0 {
			return vals[0]
		}
	}
	return newDefaultEchoValidator()
}

func (this *EchoAppServerConfig) resolveRenderer(name string) echo.Renderer {
	if rends := this.renderers[name]; len(rends) > 0 {
		return rends[0]
	}
	if name != defaultServerName {
		if rends := this.renderers[defaultServerName]; len(rends) > 0 {
			return rends[0]
		}
	}

	tplCfg := this.config.Template(name)
	fsProviders := this.templateFS[name]
	if !tplCfg.enabled && len(fsProviders) == 0 {
		return nil
	}

	ext := tplCfg.extension
	if ext == "" {
		ext = ".html"
	}

	var engine *html.Engine
	if len(fsProviders) > 0 {
		engine = html.NewFS(fsProviders[0].TemplateFS(), ext)
	} else {
		dir := tplCfg.directory
		if dir == "" {
			dir = "./views"
		}
		engine = html.New(dir, ext)
	}

	if tplCfg.leftDelim != "" && tplCfg.rightDelim != "" {
		engine.Delims(tplCfg.leftDelim, tplCfg.rightDelim)
	}
	if tplCfg.reload {
		engine.Reload(true)
	}
	if len(tplCfg.layouts) > 0 {
		engine.SetDefaultLayouts(tplCfg.layouts...)
	}
	if len(tplCfg.contextKeys) > 0 {
		engine.SetContextKeys(tplCfg.contextKeys...)
	}

	if len(this.funcMappers) > 0 {
		fnMap := TemplateFunctionMap{}.New()
		for _, mapper := range this.funcMappers {
			Try(func() {
				RaiseNilErr(fnMap.Load(mapper.FuncMap()))
			}).LogError()
		}
		engine.AddFuncMap(fnMap.FuncMap())
	}

	if cfgs, ok := this.templateConfigs[name]; ok {
		for _, customizer := range cfgs {
			customizer.TemplateConfig(engine)
		}
	}

	return engine
}
