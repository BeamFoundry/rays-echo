package controllers

import (
	"time"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-web-security/pkg/certs"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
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

// EchoServerConfiguration groups per-server YAML properties under `rays.echo.servers.<name>`.
type EchoServerConfiguration struct {
	address string
	start   EchoStartConfiguration
	config  EchoAppConfiguration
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

// EchoAppServerConfig resolves server configurations, customizers, validators, renderers,
// TLS providers, and controller-scoped error handler dispatch.
type EchoAppServerConfig struct {
	Component
	config           *EchoServersConfigurationProperties `@:"Inject"`
	configCustomizer map[string][]EchoConfig             `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	startCustomizer  map[string][]EchoStartConfig        `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	validators       map[string][]echo.Validator         `@:"Inject{GroupBy=EchoServer,Default=primary}"`
	renderers        map[string][]echo.Renderer          `@:"Inject{GroupBy=EchoServer,Default=primary}"`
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

	if r := this.resolveRenderer(name); r != nil {
		config.Renderer = r
	}

	if apps, ok := this.configCustomizer[name]; ok {
		for _, app := range apps {
			app.EchoConfig(&config)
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
	// TODO(template): Re-enable pkg/template/html auto-configuration when pkg/template is added.
	return nil
}
