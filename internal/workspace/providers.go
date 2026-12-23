package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/openai"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// ProviderConnection contains public connection settings and discovery state.
//
// Implements: J-12@1/AC-03.
type ProviderConnection struct {
	ID, Provider, Base string
	Configured         bool
	Models             []string
}

// providerSetting is a persistent endpoint without a key or discovered catalog.
//
// Implements: J-16@6/AC-24.
type providerSetting struct{ ID, Base string }

// hostSettings stores local preferences separately from project databases.
//
// Implements: J-16@6/AC-24, J-16@6/AC-26.
type hostSettings struct {
	Providers         []providerSetting
	Connection, Model string
	Agents            []acp.Adapter
	Preferred         string
	Disabled          []string
}

// providerRegistry protects catalogs, credentials and immutable settings snapshots.
//
// Implements: J-16@6/AC-24, J-16@6/AC-26.
type providerRegistry struct {
	mu          sync.Mutex
	path        string
	settings    hostSettings
	connections map[string]ProviderConnection
	keys        map[string]string
}

// ConfigureProviders restores provider connections and model preferences.
//
// Implements: J-12@1/AC-03, J-16@6/AC-24, J-16@6/AC-26, J-16@13/AC-47, J-17@1/AC-09.
func (s *Service) ConfigureProviders(directory, environmentKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	path := filepath.Join(directory, ".providers.json")
	var prefs hostSettings
	data, err := os.ReadFile(path)
	if err == nil {
		if !utf8.Valid(data) || strings.TrimSpace(string(data)) == "null" || json.Unmarshal(data, &prefs) != nil {
			return errors.New("invalid provider settings")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read provider settings: %w", err)
	}
	connections := map[string]ProviderConnection{}
	for _, p := range prefs.Providers {
		if !validConnection(p.ID) || p.ID == "environment" || !validBase(p.Base) || connections[p.ID].ID != "" {
			return errors.New("invalid saved provider connection")
		}
		connections[p.ID] = publicProvider(p)
	}
	if (prefs.Connection == "") != (prefs.Model == "") || (prefs.Connection != "" && prefs.Connection != "environment" && connections[prefs.Connection].ID == "") {
		return errors.New("invalid saved model selection")
	}
	if err := acp.Validate(prefs.Agents); err != nil {
		return fmt.Errorf("invalid saved agent settings: %w", err)
	}
	r.path = path
	r.settings = prefs
	r.keys = map[string]string{}
	if environmentKey != "" {
		connections["environment"] = ProviderConnection{ID: "environment", Provider: "OpenAI", Base: openai.DefaultBase, Configured: true}
		r.keys["environment"] = environmentKey
	}
	r.connections = connections
	return nil
}

// validBase permits HTTPS or a literal loopback HTTP address for local providers.
//
// Implements: J-16@6/AC-24.
func validBase(base string) bool {
	u, err := url.Parse(base)
	if err != nil || len(base) > 2048 || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(base, "#") || strings.HasSuffix(base, "/") {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && (net.ParseIP(u.Hostname()).IsLoopback() || u.Hostname() == "localhost")
}

// publicProvider identifies the protocol and the fixed endpoint shown before key entry.
//
// Implements: J-16@6/AC-24.
func publicProvider(p providerSetting) ProviderConnection {
	name := "OpenAI"
	if p.Base != openai.DefaultBase {
		name = "Responses API"
	}
	return ProviderConnection{ID: p.ID, Provider: name, Base: p.Base}
}

// store atomically commits a replacement without credentials under the registry lock.
//
// Implements: J-16@6/AC-24, J-16@6/AC-26.
func (r *providerRegistry) store(prefs hostSettings) error {
	if r.path == "" {
		return errors.New("host settings unavailable")
	}
	f, err := os.CreateTemp(filepath.Dir(r.path), ".providers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = errors.Join(json.NewEncoder(f).Encode(prefs), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), r.path); err != nil {
		return err
	}
	r.settings = prefs
	return nil
}

// validConnection restricts IDs to short, printable names without surrounding whitespace.
//
// Implements: J-12@1/AC-03.
func validConnection(id string) bool {
	return id != "" && len(id) <= 100 && strings.TrimSpace(id) == id && utf8.ValidString(id) &&
		!strings.ContainsFunc(id, unicode.IsControl)
}

// Providers returns detached public state for all registered connections.
//
// Implements: J-12@1/AC-03.
func (s *Service) Providers() []ProviderConnection {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	connections := make([]ProviderConnection, 0, len(r.connections))
	for _, item := range r.connections {
		item.Models = slices.Clone(item.Models)
		connections = append(connections, item)
	}
	sort.Slice(connections, func(i, j int) bool { return connections[i].ID < connections[j].ID })
	return connections
}

// RegisterProvider retains the standard OpenAI registration API.
//
// Implements: J-12@1/AC-03.
func (s *Service) RegisterProvider(id, key string) error {
	return s.RegisterEndpoint(id, openai.DefaultBase, key)
}

// RegisterEndpoint pins a connection to one base and stores only its session key in memory.
//
// Implements: J-16@6/AC-24, J-17@1/AC-09, INC-0002/AC-02.
func (s *Service) RegisterEndpoint(id, base, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	return s.registerEndpointLocked(id, base, key)
}

// registerEndpointLocked pins the endpoint and retains only a session key.
//
// Implements: INC-0002/AC-02.
func (s *Service) registerEndpointLocked(id, base, key string) error {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if !validConnection(id) || id == "environment" || !validBase(base) || !utf8.ValidString(key) || len(key) > 4096 || strings.ContainsFunc(key, unicode.IsControl) {
		return errors.New("invalid provider name, API base or credential")
	}
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	item, exists := r.connections[id]
	if exists && item.Base != base {
		return errors.New("use a new provider name for a different API base")
	}
	if !exists {
		p := providerSetting{id, base}
		prefs := r.settings
		prefs.Providers = append(slices.Clone(prefs.Providers), p)
		if err := r.store(prefs); err != nil {
			return err
		}
		item = publicProvider(p)
	}
	if key = strings.TrimSpace(key); key != "" {
		if r.keys[id] != key {
			item.Models = nil
		}
		r.keys[id] = key
		item.Configured = true
	}
	r.connections[id] = item
	return nil
}

// SetDefaultModel persists an exact catalog choice for subsequent calls.
//
// Implements: J-16@6/AC-25, J-17@1/AC-09, INC-0002/AC-02.
func (s *Service) SetDefaultModel(id, model string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	return s.setDefaultModelLocked(id, model)
}

// setDefaultModelLocked selects a model from the current catalog.
//
// Implements: INC-0002/AC-02.
func (s *Service) setDefaultModelLocked(id, model string) error {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	item := r.connections[id]
	if !item.Configured || model == "" || (!slices.Contains(item.Models, model) && !(id == "environment" && model == s.model)) {
		return errors.New("select a discovered model from a configured provider")
	}
	prefs := r.settings
	prefs.Connection, prefs.Model = id, model
	return r.store(prefs)
}

// RemoveProvider deletes a managed provider and forgets its key and default.
//
// Implements: J-16@6/AC-25, J-17@1/AC-09, INC-0002/AC-02.
func (s *Service) RemoveProvider(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	return s.removeProviderLocked(id)
}

// removeProviderLocked deletes a provider together with its credential.
//
// Implements: INC-0002/AC-02.
func (s *Service) removeProviderLocked(id string) error {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	prefs := r.settings
	i := slices.IndexFunc(prefs.Providers, func(p providerSetting) bool { return p.ID == id })
	if i < 0 {
		return errors.New("select a Workbench provider")
	}
	prefs.Providers = slices.Delete(slices.Clone(prefs.Providers), i, i+1)
	if prefs.Connection == id {
		prefs.Connection = ""
		prefs.Model = ""
	}
	if err := r.store(prefs); err != nil {
		return err
	}
	delete(r.connections, id)
	delete(r.keys, id)
	return nil
}

// defaultModel captures one consistent connection and credential for the caller.
//
// Implements: J-16@6/AC-25.
func (s *Service) defaultModel() (object.ModelHandle, smalltalk.TextCompletion, StreamingCompletion) {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.settings.Connection
	if id == "" {
		return object.ModelHandle{Connection: "environment", Model: s.model}, s.complete, s.stream
	}
	p := r.connections[id]
	h := object.ModelHandle{Connection: id, Model: r.settings.Model, Provider: p.Provider}
	if r.keys[id] == "" {
		return h, nil, nil
	}
	stream := openai.At(p.Base, r.keys[id], h.Model)
	return h, func(ctx context.Context, text string) (string, error) { return stream(ctx, text, nil) }, stream
}

// DiscoverModels refreshes one connection and keeps its previous catalog on failure.
//
// Implements: J-12@1/AC-03, INC-0002/AC-02.
func (s *Service) DiscoverModels(ctx context.Context, id string) ([]string, error) {
	r := &s.providers
	r.mu.Lock()
	base := r.connections[id].Base
	key := r.keys[id]
	r.mu.Unlock()
	if key == "" {
		return nil, errors.New("enter an API key for this session before refreshing models")
	}
	models, err := openai.ModelsAt(ctx, base, key)
	if err != nil {
		return nil, err
	}
	return r.publishModels(id, base, key, models)
}

// publishModels accepts a catalog only for the endpoint and credential that requested it.
//
// Implements: INC-0002/AC-02.
func (r *providerRegistry) publishModels(id, base, key string, models []string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keys[id] != key || r.connections[id].Base != base {
		return nil, errors.New("connection credential changed during discovery")
	}
	item := r.connections[id]
	item.Models = slices.Clone(models)
	r.connections[id] = item
	return models, nil
}

// providerCompletion resolves a registered connection and exact model to a streaming adapter.
//
// Implements: J-12@1/AC-04, J-12@1/AC-09.
func (s *Service) providerCompletion(connection, model string) (StreamingCompletion, error) {
	r := &s.providers
	r.mu.Lock()
	base := r.connections[connection].Base
	key := r.keys[connection]
	r.mu.Unlock()
	if key == "" {
		return nil, fmt.Errorf("connection %q has no session credential", connection)
	}
	return openai.At(base, key, model), nil
}

// hasProviderCredentials reports whether any registered connection can attempt execution.
//
// Implements: J-12@1/AC-04.
func (s *Service) hasProviderCredentials() bool {
	s.providers.mu.Lock()
	defer s.providers.mu.Unlock()
	return len(s.providers.keys) > 0
}

// modelIdentity resolves the public identity without selecting another adapter
// or modifying the handle used for completion and persistence.
//
// Implements: J-20@1/AC-11.
func (s *Service) modelIdentity(defaultHandle object.ModelHandle) func(object.ModelHandle) object.ModelHandle {
	return func(h object.ModelHandle) object.ModelHandle {
		if h.Connection == "" {
			h = defaultHandle
		}
		if h.Provider == "" {
			s.providers.mu.Lock()
			h.Provider = s.providers.connections[h.Connection].Provider
			s.providers.mu.Unlock()
			if h.Provider == "" && h.Connection == "environment" {
				h.Provider = "OpenAI"
			}
		}
		return h
	}
}
