package workspace

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/mcp"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/openai"
	"github.com/tideland/smalltalk-ai/internal/project"
)

var (
	errSettingsBusy  = fmt.Errorf("Settings is open in another view: %w", project.ErrConflict)
	errSettingsStale = fmt.Errorf("Settings expired or changed. Reload the current view: %w", project.ErrConflict)
)

// SettingsAccess identifies a browser owner and its application and dialog revisions.
//
// Implements: INC-0002/AC-01.
type SettingsAccess struct {
	ProjectID, Owner, Dialog string
	Panel                    object.ID
	Version, Sequence        uint64
}

// SettingsOperation carries exactly one host action, independently of panel input.
//
// Implements: INC-0002/AC-01, INC-0002/AC-02, INC-0002/AC-03, INC-0002/AC-04.
type SettingsOperation struct {
	Operation, Name, Model, Base, Credential string
	Adapter                                  acp.Adapter
	MCP                                      *mcp.Definition
}

// SettingsReply exposes the next revision and only the requested public result.
//
// Implements: INC-0002/AC-01.
type SettingsReply struct {
	Dialog   string
	Sequence uint64
	Result   any `json:",omitempty"`
}

// settingsDialog holds a renewable lease for one idle outer panel.
//
// Implements: INC-0002/AC-01.
type settingsDialog struct {
	access SettingsAccess
	until  time.Time
	cancel context.CancelFunc
}

// settingsActive releases an abandoned dialog under the workspace lock.
//
// Implements: INC-0002/AC-01.
func (s *Service) settingsActive() bool {
	if s.settings != nil && time.Now().After(s.settings.until) {
		s.endSettings()
	}
	return s.settings != nil
}

// endSettings cancels pending probes and invalidates queued panel events.
//
// Implements: INC-0002/AC-01.
func (s *Service) endSettings() {
	if s.settings != nil {
		if s.settings.cancel != nil {
			s.settings.cancel()
		}
		s.settings = nil
		s.uiVersion++
	}
}

// ResumeUI releases a lost dialog only for its owner and returns the verified panel.
//
// Implements: INC-0002/AC-01.
func (s *Service) ResumeUI(owner string) object.UIView {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsActive() && s.settings.access.Owner == owner {
		s.endSettings()
	}
	return s.currentUI()
}

// settingsPanel verifies that the request still targets the outer application.
//
// Implements: INC-0002/AC-01.
func (s *Service) settingsPanel(a SettingsAccess) bool {
	return s.state.Application && !s.state.Closed && s.state.ID == a.ProjectID &&
		s.panel != nil && s.panel.ID() == a.Panel && len(s.parents) == 0 && s.uiVersion == a.Version
}

// OpenSettings reserves input without changing the project's ownership or saved state.
//
// Implements: INC-0002/AC-01.
func (s *Service) OpenSettings(a SettingsAccess) (SettingsReply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsActive() {
		return SettingsReply{}, errSettingsBusy
	}
	if !s.settingsPanel(a) || a.Owner == "" || len(a.Owner) > 128 || a.Dialog != "" || a.Sequence != 0 {
		return SettingsReply{}, errSettingsStale
	}
	a.Dialog = rand.Text()
	a.Sequence = 1
	s.settings = &settingsDialog{access: a, until: time.Now().Add(3 * time.Minute)}
	return SettingsReply{Dialog: a.Dialog, Sequence: a.Sequence}, nil
}

// ownsSettings requires the dialog capability, current revision and original owner.
//
// Implements: INC-0002/AC-01.
func (s *Service) ownsSettings(a SettingsAccess) bool {
	return s.settingsActive() && s.settings.access == a && s.settingsPanel(a)
}

// CloseSettings returns the same application with updated capability flags.
//
// Implements: INC-0002/AC-01, INC-0002/AC-05.
func (s *Service) CloseSettings(a SettingsAccess) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownsSettings(a) {
		return object.UIView{}, errSettingsStale
	}
	s.endSettings()
	return s.currentUI(), nil
}

// Settings authorizes one operation without relaxing general Workbench guards.
//
// Implements: INC-0002/AC-01, INC-0002/AC-02, INC-0002/AC-03, INC-0002/AC-04.
func (s *Service) Settings(ctx context.Context, a SettingsAccess, op SettingsOperation) (SettingsReply, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ownsSettings(a) {
		return SettingsReply{}, errSettingsStale
	}
	if err := ctx.Err(); err != nil {
		return SettingsReply{}, err
	}
	d := s.settings
	d.until = time.Now().Add(3 * time.Minute)
	reply := SettingsReply{Dialog: a.Dialog, Sequence: a.Sequence}
	var err error
	switch op.Operation {
	case "keep-alive":
		return reply, nil
	case "providers":
		reply.Result = s.Providers()
	case "model-configuration":
		reply.Result = s.ModelConfiguration()
	case "mcp-connections":
		reply.Result = s.project.MCPConnections()
	case "check-agent":
		err = s.CheckAgent(op.Adapter)
	case "refresh-models", "test-mcp", "inspect-mcp", "test-agent":
		if d.cancel != nil {
			return SettingsReply{}, errSettingsBusy
		}
		reply.Result, err = s.settingsProbe(ctx, d, op)
	default:
		if d.cancel != nil {
			return SettingsReply{}, errSettingsBusy
		}
		if err = s.saveSettings(op); err == nil {
			d.access.Sequence++
			reply.Sequence = d.access.Sequence
		}
	}
	return reply, err
}

// saveSettings commits one host preference or stages a named project connection.
//
// Implements: INC-0002/AC-02, INC-0002/AC-03, INC-0002/AC-04.
func (s *Service) saveSettings(op SettingsOperation) error {
	switch op.Operation {
	case "register-provider":
		return s.registerEndpointLocked(op.Name, op.Base, op.Credential)
	case "default-model":
		return s.setDefaultModelLocked(op.Name, op.Model)
	case "remove-provider":
		return s.removeProviderLocked(op.Name)
	case "add-agent":
		return s.addAgentLocked(op.Adapter)
	case "default-agent", "remove-agent":
		return s.chooseAgentLocked(op.Name, op.Operation == "remove-agent")
	case "edit-mcp":
		if op.MCP == nil || op.Name != "" && op.Name != op.MCP.Name {
			return errors.New("use the Workbench to remove or rename an MCP connection")
		}
		return s.editMCPLocked(op.Name, op.MCP)
	default:
		return errors.New("unknown settings action")
	}
}

// settingsProbe releases the workspace lock for bounded external I/O and checks
// the original lease before publishing any result. Only saved aliases are tested.
//
// Implements: INC-0002/AC-01, INC-0002/AC-02, INC-0002/AC-03, INC-0002/AC-04.
func (s *Service) settingsProbe(parent context.Context, d *settingsDialog, op SettingsOperation) (any, error) {
	var probe func(context.Context) (any, error)
	var base, key string
	var models []string
	switch op.Operation {
	case "test-agent":
		for _, a := range s.activeAgents() {
			if a.Name == op.Name {
				probe = func(ctx context.Context) (any, error) { return nil, acp.Probe(ctx, a) }
				break
			}
		}
		if probe == nil {
			return nil, errors.New("select an active agent")
		}
	case "refresh-models":
		r := &s.providers
		r.mu.Lock()
		base, key = r.connections[op.Name].Base, r.keys[op.Name]
		r.mu.Unlock()
		if key == "" {
			return nil, errors.New("enter an API key for this session before refreshing models")
		}
		probe = func(ctx context.Context) (any, error) {
			var err error
			models, err = openai.ModelsAt(ctx, base, key)
			return models, err
		}
	default:
		definition, err := findMCP(s.project.MCPConnections(), op.Name)
		if err != nil {
			return nil, err
		}
		probe = func(ctx context.Context) (any, error) {
			return inspectMCP(ctx, definition, op.Operation == "inspect-mcp")
		}
	}
	access := d.access
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	d.cancel = cancel
	result, err := func() (any, error) {
		s.mu.Unlock()
		defer s.mu.Lock()
		return probe(ctx)
	}()
	d.cancel = nil
	if !s.ownsSettings(access) {
		return nil, errSettingsStale
	}
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if op.Operation == "refresh-models" {
		return s.providers.publishModels(op.Name, base, key, models)
	}
	return result, nil
}
