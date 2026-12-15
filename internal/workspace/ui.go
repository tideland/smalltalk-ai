package workspace

import (
	"context"
	"errors"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// LaunchUI evaluates a Workspace expression and validates its project changes.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-16@4/AC-17.
func (s *Service) LaunchUI(ctx context.Context, source string, ref agent.Reference) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return object.UIView{}, err
	}
	s.clearPanel()
	rollback := s.project.SourceRollback()
	if ref.Identifier != "" {
		revision, ok := s.project.Revision("query", ref.Identifier, ref.Version)
		if !ok {
			return object.UIView{}, errors.New("stage the selected class before running its Workspace expression")
		}
		if _, _, err := activateSource(s.project, revision); err != nil {
			rollback()
			return object.UIView{}, err
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	files, closeFiles := s.runFiles(s.state.DataDirectory, s.state.Path)
	defer closeFiles()
	previousWrite := s.fileWrite
	edits := newBriefEdits(s.project)
	result, _, err := smalltalk.ExecuteWithPromptBriefs(ctx, s.project.Runtime(), source, "interaction", nil,
		smalltalk.TranscriptOutput{Append: s.appendTranscript, Clear: s.clearTranscript}, nil, nil, files, s.uiAccess(edits))
	view, ok := object.PanelView(result)
	if err == nil && !ok {
		err = errors.New("a Workspace interface must return a UIPanel")
	}
	if err = s.finishUI(edits, rollback, previousWrite, err); err != nil {
		return object.UIView{}, err
	}
	s.panel = result
	return view, nil
}

// OpenRunUI returns the verified interface after releasing the completed run.
//
// Implements: J-14@1/AC-06.
func (s *Service) OpenRunUI(runID uint64) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return object.UIView{}, errors.New("the interface run is unavailable")
	}
	record := s.run.Snapshot()
	if record.ID != runID || record.State != agent.Succeeded {
		return object.UIView{}, errors.New("the selected run has no verified interface")
	}
	s.observation.Lock()
	result := s.result
	s.observation.Unlock()
	view, ok := object.PanelView(result)
	if !ok {
		return object.UIView{}, errors.New("the run did not return a UIPanel")
	}
	if err := s.release(); err != nil {
		return object.UIView{}, err
	}
	s.observation.Lock()
	s.result = nil
	s.observation.Unlock()
	s.panel = result
	return view, nil
}

// CloseUI releases the matching interface and its callback bindings.
//
// Implements: J-14@1/AC-07, J-16@4/AC-17.
func (s *Service) CloseUI(id object.ID) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if view, ok := object.PanelView(s.panel); ok && view.ID == id {
		s.clearPanel()
	}
}

// DispatchUI invokes one event while the service owns the runtime.
//
// Implements: J-14@1/AC-07.
func (s *Service) DispatchUI(ctx context.Context, panel, control object.ID, selection string, values map[object.ID]string) (object.UIView, error) {
	return s.DispatchUIProgress(ctx, panel, control, selection, values, nil)
}

// DispatchUIProgress publishes intermediate panel snapshots while retaining exclusive ownership.
//
// Implements: J-16@2/AC-11, J-16@4/AC-17.
func (s *Service) DispatchUIProgress(ctx context.Context, panel, control object.ID, selection string, values map[object.ID]string, publish func(object.UIView) error) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return object.UIView{}, err
	}
	view, ok := object.PanelView(s.panel)
	if !ok || view.ID != panel {
		return object.UIView{}, errors.New("the interface is no longer active")
	}
	rt := s.project.Runtime()
	block, args, err := rt.UIAction(s.panel, control, selection, values)
	if err != nil {
		return object.UIView{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	files, closeFiles := s.runFiles(s.state.DataDirectory, s.state.Path)
	defer closeFiles()
	rollback := s.project.SourceRollback()
	previousWrite := s.fileWrite
	edits := newBriefEdits(s.project)
	access := s.uiAccess(edits)
	resolve, closeMCP := sourceMCP(s.project)
	defer closeMCP(ctx)
	access.MCP = resolve
	if s.panelAgents == nil {
		s.panelAgents = s.agentScope()
	} else {
		s.panelAgents.Adapters = s.activeAgents()
	}
	access.Agents = s.panelAgents
	access.Refresh = func(v object.UIView) error {
		if v.ID != panel {
			return errors.New("cannot refresh a different panel")
		}
		if publish != nil {
			return publish(v)
		}
		return nil
	}
	_, complete, _ := s.defaultModel()
	access.SelectModel = func(h object.ModelHandle) (smalltalk.TextCompletion, error) {
		stream, err := s.providerCompletion(h.Connection, h.Model)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, text string) (string, error) { return stream(ctx, text, nil) }, nil
	}
	_, err = smalltalk.InvokeUIBlock(ctx, rt, block, args, files, complete, access,
		smalltalk.TranscriptOutput{Append: s.appendTranscript, Clear: s.clearTranscript})
	if err = s.finishUI(edits, rollback, previousWrite, err); err != nil {
		s.clearPanel()
		return object.UIView{}, err
	}
	view, _ = object.PanelView(s.panel)
	return view, nil
}

// uiAccess exposes ordinary project changes and Brief operations to callbacks.
//
// Implements: J-14@1/AC-07.
func (s *Service) uiAccess(edits *briefEdits) smalltalk.PromptBriefAccess {
	return smalltalk.PromptBriefAccess{Project: projectSource(s.project), Resolve: edits.resolveActive, Stage: edits.stageActive}
}

// finishUI validates durable changes or rolls the project back on failure.
//
// Implements: J-14@1/AC-07.
func (s *Service) finishUI(edits *briefEdits, rollback func(), previousWrite *fileWrite, err error) error {
	if err == nil {
		err = s.project.ValidateSourceState(applicationRootPrefix)
	}
	if err == nil {
		err = s.applyBriefEdits(edits)
	}
	s.observation.Lock()
	defer s.observation.Unlock()
	if err != nil {
		rollback()
		s.fileWrite = previousWrite
		return err
	}
	if s.fileWrite != nil && s.fileWrite != previousWrite {
		s.fileWrite.verifiedUI = true
	}
	s.state.Dirty = true
	return nil
}

// uiClassReferences describes transient classes without adding them to snapshots.
//
// Implements: J-14@1/AC-07.
func uiClassReferences() []ClassRevision {
	return []ClassRevision{
		{Class: "UI", Superclass: "Object", Builtin: true, Methods: fileReferences("UI",
			[]string{"appearance", "show", "hide", "text: label", "foreground: color", "background: color"})},
		{Class: "UIPanel", Superclass: "UI", Builtin: true, Methods: fileReferences("UIPanel",
			[]string{"layout", "refresh", "paddingX: horizontal y: vertical", "columns: columns rows: rows", "add: control column: column row: row width: width height: height"})},
		{Class: "UITextInput", Superclass: "UI", Builtin: true, Methods: fileReferences("UITextInput",
			[]string{"accessing", "value", "value: text"})},
		{Class: "UIButton", Superclass: "UI", Builtin: true, Methods: fileReferences("UIButton",
			[]string{"events", "onAction: block"})},
		{Class: "UIList", Superclass: "UI", Builtin: true, Methods: fileReferences("UIList",
			[]string{"items", "addItem: label", "value"}, []string{"events", "onSelect: block"})},
		{Class: "UITextOutput", Superclass: "UI", Builtin: true},
		{Class: "UIIndicator", Superclass: "UI", Builtin: true},
		{Class: "UIProgressBar", Superclass: "UI", Builtin: true, Methods: fileReferences("UIProgressBar",
			[]string{"progress", "maximum: limit", "progress: value"})},
	}
}

// agentScope allocates a private session registry for one owner.
//
// Implements: J-16@4/AC-17.
func (s *Service) agentScope() *smalltalk.AgentScope {
	return &smalltalk.AgentScope{Adapters: s.activeAgents(), ConfigError: s.adapterError}
}

// clearPanel disposes retained ACP sessions before dropping the panel.
//
// Implements: J-16@4/AC-17.
func (s *Service) clearPanel() {
	s.panelAgents.Close()
	s.panelAgents = nil
	s.panel = nil
}
