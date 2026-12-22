// Package internal implements the [core.SessionStoreProvider] service that resolves
// named session store drivers and instances.
package internal

import (
	"fmt"
	"strings"
	"sync"

	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

type sessionStoreInstance struct {
	Provider string
	Instance string
}

// SessionPrimaryProperties binds the `rays.echo.sessions.primary` driver name.
type SessionPrimaryProperties struct {
	ConfigurationProperties `Name:"rays.echo.sessions"`
	primary                 string
}

var _, _ = any(&SessionPrimaryProperties{}).(Stereotype)

// SessionStoreProviderService discovers [SessionStoreEngine] drivers registered in the
// container and resolves store identifiers of the form "", "default", "<driver>", or
// "<driver>:<instance>".
type SessionStoreProviderService struct {
	Service
	//
	primary    sessions.Store                `@:"Inject"`
	primaryCfg *SessionPrimaryProperties     `@:"Inject"`
	providers  map[string]SessionStoreEngine `@:"Inject"`
	//
	cache map[sessionStoreInstance]sessions.Store
	mu    *sync.Mutex
}

var (
	_    SessionStoreProvider = &SessionStoreProviderService{}
	_    BeamPostConstruct    = &SessionStoreProviderService{}
	_, _                      = any(&SessionStoreProviderService{}).(Stereotype)
)

// New initializes a new [SessionStoreProviderService] with an empty store cache.
func (this SessionStoreProviderService) New() *SessionStoreProviderService {
	this.cache = map[sessionStoreInstance]sessions.Store{}
	this.mu = &sync.Mutex{}
	return &this
}

// PostConstruct implements [BeamPostConstruct], seeding the cache so explicit aliases
// for the configured primary driver (e.g. "memory" or "memory:primary") reuse the
// injected primary store instead of creating a duplicate instance.
func (this *SessionStoreProviderService) PostConstruct() Error {
	if this.primaryCfg.primary != "" {
		this.cache[sessionStoreInstance{
			Provider: this.primaryCfg.primary,
			Instance: "primary",
		}] = this.primary
	}
	return nil
}

// Provide resolves a [sessions.Store] by name:
//   - "" or "default" returns the configured primary store;
//   - "<driver>" resolves instance "primary" on that driver;
//   - "<driver>:<instance>" resolves the named instance on that driver;
//   - unknown drivers return an UnknownSessionStore [Error].
func (this *SessionStoreProviderService) Provide(name string) (sessions.Store, Error) {
	if name == "" || name == "default" {
		return this.primary, nil
	}

	provider, instance, hasInstance := strings.Cut(name, ":")
	if !hasInstance || instance == "" {
		instance = "primary"
	}
	cfg := sessionStoreInstance{
		Provider: provider,
		Instance: instance,
	}

	this.mu.Lock()
	defer this.mu.Unlock()

	if s, ok := this.cache[cfg]; ok {
		return s, nil
	}
	if p, ok := this.providers[cfg.Provider]; ok {
		st, err := p.Store(cfg.Instance)
		if err != nil {
			return nil, err
		}
		this.cache[cfg] = st
		return st, nil
	}
	return nil, NewError("UnknownSessionStore", fmt.Sprintf("unknown session store driver %q", cfg.Provider))
}
