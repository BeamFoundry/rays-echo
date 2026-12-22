package memory

import (
	"sync"
	"time"

	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

type memoryConfig struct {
	path        string
	domain      string
	sameSite    string
	gcInterval  time.Duration
	maxAge      int
	secure      bool
	httpOnly    bool
	partitioned bool
}

func (this memoryConfig) Config() MemoryConfig {
	cfg := DefaultMemoryConfig()
	cfg.GCInterval = this.gcInterval
	if this.path != "" {
		cfg.Options.Path = this.path
	}
	cfg.Options.Domain = this.domain
	cfg.Options.MaxAge = this.maxAge
	cfg.Options.Secure = this.secure
	cfg.Options.HttpOnly = this.httpOnly
	cfg.Options.Partitioned = this.partitioned
	cfg.Options.SameSite = ParseSameSite(this.sameSite)
	return cfg
}

// MemoryConfigurationProperties binds `rays.echo.sessions.memory.*` YAML configuration.
type MemoryConfigurationProperties struct {
	ConfigurationProperties `Name:"rays.echo.sessions"`
	//
	memory map[string]memoryConfig
}

var _, _ = any(&MemoryConfigurationProperties{}).(Stereotype)

// Config returns the resolved [MemoryConfig] for instance name, falling back to "primary".
func (this MemoryConfigurationProperties) Config(name string) MemoryConfig {
	c, ok := this.memory[name]
	if !ok {
		c = this.memory["primary"]
	}
	return c.Config()
}

type memoryStoreEngine struct {
	cfg      *MemoryConfigurationProperties
	override Optional[MemoryConfigOverride]
	stores   []*MemoryStore
	mu       sync.Mutex
}

func (this *memoryStoreEngine) Store(name string) (sessions.Store, Error) {
	cfg := this.cfg.Config(name)
	if override, ok := this.override.Get(); ok {
		override.MemoryConfigOverride(name, &cfg)
	}
	if err := ValidateCookieOptions(cfg.Options); err != nil {
		return nil, err
	}
	store := New(cfg)
	this.mu.Lock()
	this.stores = append(this.stores, store)
	this.mu.Unlock()
	return store, nil
}

func (this *memoryStoreEngine) closeAll() {
	this.mu.Lock()
	stores := this.stores
	this.stores = nil
	this.mu.Unlock()
	for _, s := range stores {
		s.Close()
	}
}

// MemoryAutoConfig registers the "memory" [SessionStoreEngine] and, when
// `rays.echo.sessions.primary` is "memory", the default [sessions.Store] Beam.
type MemoryAutoConfig struct {
	Configuration
	cfg      *MemoryConfigurationProperties `@:"Inject"`
	engine   *memoryStoreEngine
	override Optional[MemoryConfigOverride] `@:"Inject"`
}

var (
	_    BeamShutdown = &MemoryAutoConfig{}
	_, _              = any(&MemoryAutoConfig{}).(Stereotype)
)

// Memory registers the "memory" [SessionStoreEngine] Beam.
func (this *MemoryAutoConfig) Memory(
	_ struct {
		Qualifier `Name:"memory"`
	},
) SessionStoreEngine {
	this.engine = &memoryStoreEngine{
		cfg:      this.cfg,
		override: this.override,
	}
	return this.engine
}

// MemoryDefault registers the primary [sessions.Store] Beam when `rays.echo.sessions.primary` is "memory".
func (this *MemoryAutoConfig) MemoryDefault(
	that struct {
		Qualifier             `Name:"memory"`
		ConditionalOnProperty `Name:"rays.echo.sessions.primary" HavingValue:"memory"`
		provider              SessionStoreEngine `@:"Inject,Qualifier{memory}"`
	},
) (sessions.Store, Error) {
	return that.provider.Store("primary")
}

// Shutdown closes all in-memory stores created by this configuration, stopping background GC goroutines.
func (this *MemoryAutoConfig) Shutdown() Error {
	if this.engine != nil {
		this.engine.closeAll()
	}
	return nil
}
