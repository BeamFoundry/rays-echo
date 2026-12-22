package gorilla

import (
	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	"github.com/BeamFoundry/rays-echo/pkg/sessions/drivers/memory"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/lang"
)

type cookieConfig struct {
	path        string
	domain      string
	sameSite    string
	keyPairs    []string
	maxAge      int
	secure      bool
	httpOnly    bool
	partitioned bool
}

func (this *cookieConfig) Config() CookieStoreConfig {
	keyPairs := make([][]byte, 0, len(this.keyPairs))
	for _, k := range this.keyPairs {
		keyPairs = append(keyPairs, []byte(k))
	}
	cookiePath := this.path
	if cookiePath == "" {
		cookiePath = "/"
	}
	return CookieStoreConfig{
		KeyPairs: keyPairs,
		Options: sessions.Options{
			Path:        cookiePath,
			Domain:      this.domain,
			MaxAge:      this.maxAge,
			Secure:      this.secure,
			HttpOnly:    this.httpOnly,
			Partitioned: this.partitioned,
			SameSite:    memory.ParseSameSite(this.sameSite),
		},
	}
}

// CookieConfigurationProperties binds `rays.echo.sessions.cookie.*` YAML configuration.
type CookieConfigurationProperties struct {
	ConfigurationProperties `Name:"rays.echo.sessions"`
	//
	cookie map[string]cookieConfig
}

var _, _ = any(&CookieConfigurationProperties{}).(Stereotype)

// Config returns the resolved [CookieStoreConfig] for instance name, falling back to "primary".
func (this CookieConfigurationProperties) Config(name string) CookieStoreConfig {
	c, ok := this.cookie[name]
	if !ok {
		c = this.cookie["primary"]
	}
	return c.Config()
}

type cookieStoreEngine struct {
	cfg      *CookieConfigurationProperties
	override Optional[CookieStoreConfigOverride]
}

func (this *cookieStoreEngine) Store(name string) (sessions.Store, Error) {
	cfg := this.cfg.Config(name)
	if override, ok := this.override.Get(); ok {
		override.CookieStoreConfigOverride(name, &cfg)
	}
	if err := memory.ValidateCookieOptions(cfg.Options); err != nil {
		return nil, err
	}
	store := sessions.NewCookieStore(cfg.KeyPairs...)
	opts := cfg.Options
	store.Options = &opts
	store.MaxAge(opts.MaxAge)
	return store, nil
}

// CookieAutoConfig registers the "cookie" [SessionStoreEngine] and, when
// `rays.echo.sessions.primary` is "cookie", the default [sessions.Store] Beam.
type CookieAutoConfig struct {
	Configuration
	cfg      *CookieConfigurationProperties      `@:"Inject"`
	override Optional[CookieStoreConfigOverride] `@:"Inject"`
}

var _, _ = any(&CookieAutoConfig{}).(Stereotype)

// Cookie registers the "cookie" [SessionStoreEngine] Beam.
func (this *CookieAutoConfig) Cookie(
	_ struct {
		Qualifier `Name:"cookie"`
	},
) SessionStoreEngine {
	return &cookieStoreEngine{cfg: this.cfg, override: this.override}
}

// CookieDefault registers the primary [sessions.Store] Beam when `rays.echo.sessions.primary` is "cookie".
func (this *CookieAutoConfig) CookieDefault(
	that struct {
		Qualifier             `Name:"cookie"`
		ConditionalOnProperty `Name:"rays.echo.sessions.primary" HavingValue:"cookie"`
		provider              SessionStoreEngine `@:"Inject,Qualifier{cookie}"`
	},
) (sessions.Store, Error) {
	return that.provider.Store("primary")
}

type filesystemConfig struct {
	maxLength   *int
	path        string
	cookiePath  string
	domain      string
	sameSite    string
	keyPairs    []string
	maxAge      int
	secure      bool
	httpOnly    bool
	partitioned bool
}

func (this *filesystemConfig) Config() FilesystemStoreConfig {
	keyPairs := make([][]byte, 0, len(this.keyPairs))
	for _, k := range this.keyPairs {
		keyPairs = append(keyPairs, []byte(k))
	}
	cookiePath := this.cookiePath
	if cookiePath == "" {
		cookiePath = "/"
	}
	maxLength := 4096
	if this.maxLength != nil {
		maxLength = *this.maxLength
	}
	return FilesystemStoreConfig{
		Path:      this.path,
		MaxLength: maxLength,
		KeyPairs:  keyPairs,
		Options: sessions.Options{
			Path:        cookiePath,
			Domain:      this.domain,
			MaxAge:      this.maxAge,
			Secure:      this.secure,
			HttpOnly:    this.httpOnly,
			Partitioned: this.partitioned,
			SameSite:    memory.ParseSameSite(this.sameSite),
		},
	}
}

// FilesystemConfigurationProperties binds `rays.echo.sessions.filesystem.*` YAML configuration.
type FilesystemConfigurationProperties struct {
	ConfigurationProperties `Name:"rays.echo.sessions"`
	//
	filesystem map[string]filesystemConfig
}

var _, _ = any(&FilesystemConfigurationProperties{}).(Stereotype)

// Config returns the resolved [FilesystemStoreConfig] for instance name, falling back to "primary".
func (this FilesystemConfigurationProperties) Config(name string) FilesystemStoreConfig {
	c, ok := this.filesystem[name]
	if !ok {
		c = this.filesystem["primary"]
	}
	return c.Config()
}

type filesystemStoreEngine struct {
	cfg      *FilesystemConfigurationProperties
	override Optional[FilesystemStoreConfigOverride]
}

func (this *filesystemStoreEngine) Store(name string) (sessions.Store, Error) {
	cfg := this.cfg.Config(name)
	if override, ok := this.override.Get(); ok {
		override.FilesystemStoreConfigOverride(name, &cfg)
	}
	if err := memory.ValidateCookieOptions(cfg.Options); err != nil {
		return nil, err
	}
	if cfg.Options.MaxAge <= 0 {
		return nil, NewError("InvalidSessionConfig", "filesystem session maxAge must be positive (Gorilla treats MaxAge <= 0 as deletion)")
	}
	if cfg.MaxLength < 0 {
		return nil, NewError("InvalidSessionConfig", "filesystem session maxLength cannot be negative")
	}
	store := sessions.NewFilesystemStore(cfg.Path, cfg.KeyPairs...)
	opts := cfg.Options
	store.Options = &opts
	store.MaxAge(opts.MaxAge)
	store.MaxLength(cfg.MaxLength)
	return store, nil
}

// FilesystemAutoConfig registers the "filesystem" [SessionStoreEngine] and, when
// `rays.echo.sessions.primary` is "filesystem", the default [sessions.Store] Beam.
type FilesystemAutoConfig struct {
	Configuration
	cfg      *FilesystemConfigurationProperties      `@:"Inject"`
	override Optional[FilesystemStoreConfigOverride] `@:"Inject"`
}

var _, _ = any(&FilesystemAutoConfig{}).(Stereotype)

// Filesystem registers the "filesystem" [SessionStoreEngine] Beam.
func (this *FilesystemAutoConfig) Filesystem(
	_ struct {
		Qualifier `Name:"filesystem"`
	},
) SessionStoreEngine {
	return &filesystemStoreEngine{cfg: this.cfg, override: this.override}
}

// FilesystemDefault registers the primary [sessions.Store] Beam when `rays.echo.sessions.primary` is "filesystem".
func (this *FilesystemAutoConfig) FilesystemDefault(
	that struct {
		Qualifier             `Name:"filesystem"`
		ConditionalOnProperty `Name:"rays.echo.sessions.primary" HavingValue:"filesystem"`
		provider              SessionStoreEngine `@:"Inject,Qualifier{filesystem}"`
	},
) (sessions.Store, Error) {
	return that.provider.Store("primary")
}
