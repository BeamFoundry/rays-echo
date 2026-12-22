// Package memory provides a default in-memory [sessions.Store] implementation
// modeled after Gorilla's CookieStore without encryption or signing keys.
package memory

import (
	"bytes"
	"crypto/rand"
	"encoding/gob"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/sessions"

	. "github.com/BeamFoundry/rays/pkg/lang"
)

// ErrSessionInvalidated is returned by [MemoryStore.Save] when attempting to persist
// an existing session whose entry has already been deleted or expired.
var ErrSessionInvalidated = errors.New("memory session has been invalidated")

// MemoryConfig holds configuration options for creating a [*MemoryStore].
type MemoryConfig struct {
	// Options defines default cookie attributes applied to newly created sessions.
	Options sessions.Options
	// GCInterval controls how often expired sessions are swept from memory.
	// A non-positive duration disables the background sweep goroutine.
	GCInterval time.Duration
}

// MemoryConfigOverride is an interface a [core.Component] may implement to customize
// the [MemoryConfig] used when creating a named in-memory session store instance.
type MemoryConfigOverride interface {
	MemoryConfigOverride(instance string, config *MemoryConfig)
}

type memoryEntry struct {
	expiresAt time.Time
	name      string
	data      []byte
}

// MemoryStore is a concurrency-safe, in-memory [sessions.Store] modeled as a trimmed-down
// alternative to Gorilla's [sessions.CookieStore] without encryption or signing keys.
//
// The cookie stores only an opaque random session identifier while session values remain
// in server memory. Values are serialized with [encoding/gob] on save and decoded on load
// to detach mutable state across requests and match Gorilla's CookieStore and FilesystemStore
// semantics (custom types must be registered via [gob.Register], and unregistered pointers
// to built-in primitives decode as their base value types).
type MemoryStore struct {
	// Options holds the default cookie options for sessions created by this store.
	Options   *sessions.Options
	entries   map[string]memoryEntry
	done      chan struct{}
	mu        sync.RWMutex
	closeOnce sync.Once
}

var _ sessions.Store = &MemoryStore{}

// DefaultMemoryConfig returns the default [MemoryConfig] used by [New] when options
// are omitted.
func DefaultMemoryConfig() MemoryConfig {
	return MemoryConfig{
		GCInterval: 10 * time.Second,
		Options: sessions.Options{
			Path:     "/",
			MaxAge:   1800,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		},
	}
}

// New creates a new [*MemoryStore] initialized with cfg.
// If cfg.GCInterval is positive, a background goroutine periodically removes expired
// sessions until [MemoryStore.Close] is called.
func New(cfg MemoryConfig) *MemoryStore {
	opts := cfg.Options
	if opts.Path == "" {
		opts.Path = "/"
	}
	store := &MemoryStore{
		Options: &opts,
		entries: map[string]memoryEntry{},
		done:    make(chan struct{}),
	}
	if cfg.GCInterval > 0 {
		go store.gcLoop(cfg.GCInterval)
	}
	return store
}

// ParseSameSite converts a YAML string ("Default", "Lax", "Strict", "None") into an
// [http.SameSite] constant, defaulting to [http.SameSiteLaxMode] for unrecognized values.
func ParseSameSite(val string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "default":
		return http.SameSiteDefaultMode
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

// ValidateCookieOptions validates browser cookie attribute invariants.
// Both SameSite=None and Partitioned=true require Secure=true.
func ValidateCookieOptions(opts sessions.Options) Error {
	if opts.SameSite == http.SameSiteNoneMode && !opts.Secure {
		return NewError("InvalidSessionConfig", "cookie SameSite=None requires Secure=true")
	}
	if opts.Partitioned && !opts.Secure {
		return NewError("InvalidSessionConfig", "cookie Partitioned=true requires Secure=true")
	}
	return nil
}

func encodeSessionValues(values map[any]any) ([]byte, error) {
	if len(values) == 0 {
		return nil, nil
	}
	var buf bytes.Buffer
	if err := gob.NewEncoder(&buf).Encode(&values); err != nil {
		return nil, fmt.Errorf("encode memory session values: %w", err)
	}
	return buf.Bytes(), nil
}

func decodeSessionValues(data []byte) (map[any]any, error) {
	values := map[any]any{}
	if len(data) == 0 {
		return values, nil
	}
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&values); err != nil {
		return nil, fmt.Errorf("decode memory session values: %w", err)
	}
	return values, nil
}

// MaxAge sets the default MaxAge (in seconds) on the store's cookie options.
func (s *MemoryStore) MaxAge(age int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Options == nil {
		s.Options = &sessions.Options{Path: "/"}
	}
	s.Options.MaxAge = age
}

// Get returns a cached session for the current request, or creates a new one via [MemoryStore.New].
func (s *MemoryStore) Get(r *http.Request, name string) (*sessions.Session, error) {
	return sessions.GetRegistry(r).Get(s, name)
}

// New returns a session for the given name without adding it to the registry.
// If the incoming request carries a cookie matching an active, non-expired entry in memory,
// its stored values are cloned into the returned session and IsNew is set to false.
func (s *MemoryStore) New(r *http.Request, name string) (*sessions.Session, error) {
	session := sessions.NewSession(s, name)
	s.mu.RLock()
	opts := s.defaultOptionsLocked()
	s.mu.RUnlock()
	session.Options = &opts
	session.IsNew = true

	c, err := r.Cookie(name)
	if err != nil || c.Value == "" {
		//nolint:nilerr // Missing or empty session cookie yields a new session without error.
		return session, nil
	}

	now := time.Now()
	s.mu.Lock()
	entry, ok := s.entries[c.Value]
	if ok && !entry.expiresAt.IsZero() && now.After(entry.expiresAt) {
		delete(s.entries, c.Value)
		ok = false
	}
	s.mu.Unlock()
	if !ok || entry.name != name {
		return session, nil
	}

	values, err := decodeSessionValues(entry.data)
	if err != nil {
		return session, err
	}
	session.ID = c.Value
	session.Values = values
	session.IsNew = false
	return session, nil
}

// Save persists session values in memory and writes the session cookie to w.
// When session.Options.MaxAge < 0, the session is deleted from memory and an expired
// deletion cookie is sent to the client.
func (s *MemoryStore) Save(_ *http.Request, w http.ResponseWriter, session *sessions.Session) error {
	return s.save(w, session, "")
}

// RotateSave atomically retires oldID and persists session under a new ID after encoding
// succeeds, preventing loss of the predecessor session if serialization fails.
func (s *MemoryStore) RotateSave(_ *http.Request, w http.ResponseWriter, oldID string, session *sessions.Session) error {
	return s.save(w, session, oldID)
}

func (s *MemoryStore) save(w http.ResponseWriter, session *sessions.Session, rotateFromID string) error {
	if session.Options == nil {
		s.mu.RLock()
		opts := s.defaultOptionsLocked()
		s.mu.RUnlock()
		session.Options = &opts
	}

	if session.Options.MaxAge < 0 {
		s.mu.Lock()
		if session.ID != "" {
			delete(s.entries, session.ID)
		}
		if rotateFromID != "" {
			delete(s.entries, rotateFromID)
		}
		s.mu.Unlock()
		http.SetCookie(w, sessions.NewCookie(session.Name(), "", session.Options))
		return nil
	}

	if session.ID == "" {
		session.ID = rand.Text() + rand.Text()
	}

	now := time.Now()
	var expiresAt time.Time
	if session.Options.MaxAge > 0 {
		expiresAt = now.Add(time.Duration(session.Options.MaxAge) * time.Second)
	}

	data, err := encodeSessionValues(session.Values)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if !session.IsNew {
		existing, ok := s.entries[session.ID]
		if !ok || existing.name != session.Name() || (!existing.expiresAt.IsZero() && now.After(existing.expiresAt)) {
			if ok && existing.name == session.Name() {
				delete(s.entries, session.ID)
			}
			s.mu.Unlock()
			return ErrSessionInvalidated
		}
	}
	if rotateFromID != "" {
		delete(s.entries, rotateFromID)
	}
	s.entries[session.ID] = memoryEntry{
		name:      session.Name(),
		data:      data,
		expiresAt: expiresAt,
	}
	s.mu.Unlock()

	session.IsNew = false
	http.SetCookie(w, sessions.NewCookie(session.Name(), session.ID, session.Options))
	return nil
}

// Delete removes the entry for id from memory.
func (s *MemoryStore) Delete(id string) {
	s.mu.Lock()
	delete(s.entries, id)
	s.mu.Unlock()
}

// Close stops the background garbage-collection goroutine (if running).
// Close is safe to call multiple times.
func (s *MemoryStore) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
	})
}

func (s *MemoryStore) defaultOptionsLocked() sessions.Options {
	if s.Options != nil {
		return *s.Options
	}
	return DefaultMemoryConfig().Options
}

func (s *MemoryStore) gcLoop(interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.done:
			return
		case now := <-ticker.C:
			s.cleanup(now)
		}
	}
}

func (s *MemoryStore) cleanup(now time.Time) {
	s.mu.Lock()
	for id, entry := range s.entries {
		if !entry.expiresAt.IsZero() && now.After(entry.expiresAt) {
			delete(s.entries, id)
		}
	}
	s.mu.Unlock()
}
