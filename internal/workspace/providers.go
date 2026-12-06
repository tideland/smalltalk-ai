package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/openai"
)

// ProviderConnection contains public connection settings and discovery state.
//
// Implements: J-12@1/AC-03.
type ProviderConnection struct {
	ID, Provider string
	Configured   bool
	Models       []string
}

// providerRegistry owns local settings and session credentials separately from project storage.
//
// Implements: J-12@1/AC-03, J-12@1/AC-04.
type providerRegistry struct {
	mu          sync.Mutex
	path        string
	connections map[string]ProviderConnection
	keys        map[string]string
}

// ConfigureProviders initializes host provider registration from the project directory.
//
// Implements: J-12@1/AC-03.
func (s *Service) ConfigureProviders(directory, environmentKey string) error {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	r.path = filepath.Join(directory, ".providers.json")
	r.connections = make(map[string]ProviderConnection)
	r.keys = make(map[string]string)
	data, err := os.ReadFile(r.path)
	if err == nil {
		var ids []string
		if !utf8.Valid(data) || json.Unmarshal(data, &ids) != nil {
			return errors.New("invalid provider settings")
		}
		for _, id := range ids {
			if !validConnection(id) || id == "environment" {
				return errors.New("invalid saved provider connection ID")
			}
			r.connections[id] = ProviderConnection{ID: id, Provider: "OpenAI"}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read provider settings: %w", err)
	}
	if environmentKey != "" {
		r.connections["environment"] = ProviderConnection{ID: "environment", Provider: "OpenAI", Configured: true}
		r.keys["environment"] = environmentKey
	}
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

// RegisterProvider registers an OpenAI connection and replaces its session credential when supplied.
//
// Implements: J-12@1/AC-03.
func (s *Service) RegisterProvider(id, key string) error {
	if !validConnection(id) || id == "environment" || !utf8.ValidString(key) || len(key) > 4096 || strings.ContainsFunc(key, unicode.IsControl) {
		return errors.New("invalid connection ID or credential")
	}
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.path == "" {
		return errors.New("provider registration is unavailable")
	}
	if _, exists := r.connections[id]; !exists {
		ids := []string{id}
		for name := range r.connections {
			if name != "environment" {
				ids = append(ids, name)
			}
		}
		slices.Sort(ids)
		if err := writeProviderSettings(r.path, ids); err != nil {
			return err
		}
		r.connections[id] = ProviderConnection{ID: id, Provider: "OpenAI"}
	}
	if key = strings.TrimSpace(key); key != "" {
		r.keys[id] = key
		item := r.connections[id]
		item.Configured = true
		r.connections[id] = item
	}
	return nil
}

// writeProviderSettings atomically persists connection IDs without credentials.
//
// Implements: J-12@1/AC-03.
func writeProviderSettings(path string, ids []string) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".providers-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(ids)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// DiscoverModels refreshes one connection and keeps its previous catalog on failure.
//
// Implements: J-12@1/AC-03.
func (s *Service) DiscoverModels(ctx context.Context, id string) ([]string, error) {
	r := &s.providers
	r.mu.Lock()
	key := r.keys[id]
	r.mu.Unlock()
	if key == "" {
		return nil, errors.New("enter an API key for this session before refreshing models")
	}
	models, err := openai.ListModels(ctx, key)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.keys[id] != key {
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
	key := r.keys[connection]
	r.mu.Unlock()
	if key == "" {
		return nil, fmt.Errorf("connection %q has no session credential", connection)
	}
	return openai.NewStreamingCompletion(key, model), nil
}

// hasProviderCredentials reports whether any registered connection can attempt execution.
//
// Implements: J-12@1/AC-04.
func (s *Service) hasProviderCredentials() bool {
	s.providers.mu.Lock()
	defer s.providers.mu.Unlock()
	return len(s.providers.keys) > 0
}
