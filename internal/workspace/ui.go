package workspace

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// LaunchUI evaluates a Workspace expression and validates its project changes.
//
// Implements: J-14@1/AC-06, J-14@1/AC-07, J-16@4/AC-17, J-17@1/AC-08, J-17@1/AC-09, J-17@1/AC-21, J-20@1/AC-01, J-20@1/AC-04.
func (s *Service) LaunchUI(ctx context.Context, source string, ref agent.Reference) (_ object.UIView, problem error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return object.UIView{}, err
	}
	ctx, recorder := s.beginDiagnostics(ctx, "Workspace UI")
	if recorder != nil {
		defer func() { s.history.Add(recorder.Finish(problem)) }()
	}
	s.clearPanel()
	priorDirty := s.state.Dirty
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
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, object.DirectUIKey{}, s.direct), 5*time.Second)
	defer cancel()
	files, closeFiles := s.runFiles(s.state.DataDirectory, s.state.Path)
	defer closeFiles()
	previousWrite := s.fileWrite
	edits := newBriefEdits(s.project)
	access := s.uiAccess(edits)
	access.Agents = s.agentScope()
	defer access.Agents.Close()
	result, _, err := smalltalk.ExecuteWithPromptBriefs(ctx, s.project.Runtime(), source, "interaction", nil,
		smalltalk.TranscriptOutput{Append: s.appendTranscript, Clear: s.clearTranscript}, nil, nil, files, access)
	view, ok := object.PanelView(result)
	if err == nil && !ok {
		err = errors.New("a Workspace interface must return a UIPanel")
	}
	if err = s.finishUI(edits, rollback, previousWrite, err); err != nil {
		return object.UIView{}, err
	}
	return s.beginUI(result, view, priorDirty), nil
}

// OpenRunUI returns the verified interface after releasing the completed run.
//
// Implements: J-14@1/AC-06, J-17@1/AC-08, J-17@1/AC-09.
func (s *Service) OpenRunUI(runID uint64) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.runner == nil || s.run == nil || s.panel != nil {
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
	priorDirty := s.state.Dirty
	if err := s.release(); err != nil {
		return object.UIView{}, err
	}
	s.observation.Lock()
	s.result = nil
	s.observation.Unlock()
	return s.beginUI(result, view, priorDirty), nil
}

// beginUI keeps the Workbench's prior staged status until the outer application exits.
//
// Implements: J-17@1/AC-08, J-17@1/AC-09, J-17@1/AC-10, INC-0002/AC-05.
func (s *Service) beginUI(result *object.Object, view object.UIView, priorDirty bool) object.UIView {
	s.state.Application = view.Application || s.direct
	if s.state.Application && !s.direct {
		s.state.Dirty = priorDirty
	}
	s.panel = result
	s.uiVersion++
	view.Version = s.uiVersion
	s.applyCapabilities(&view, 0)
	return view
}

// CloseUI closes the current panel through the shared exit path.
//
// Implements: J-17@1/AC-10, INC-0002/AC-01.
func (s *Service) CloseUI(id object.ID) (object.UIView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsActive() {
		return object.UIView{}, errSettingsBusy
	}
	return s.closeOwned(id)
}

// closeOwned restores a parent or commits a direct application before releasing it.
//
// Implements: J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-12.
func (s *Service) closeOwned(id object.ID) (object.UIView, error) {
	if s.panel == nil || s.panel.ID() != id {
		return object.UIView{}, errors.New("stale interface close")
	}
	if n := len(s.parents); n > 0 {
		s.panel = s.parents[n-1]
		s.parents[n-1] = nil
		s.parents = s.parents[:n-1]
		s.uiVersion++
		return s.currentUI(), nil
	}
	if s.state.Application && !s.direct {
		s.state.Dirty = true
	}
	s.applyLearned(s.pendingLearned)
	s.pendingLearned = nil
	if s.direct {
		if err := s.saveOwned(); err != nil {
			return object.UIView{}, err
		}
	}
	s.clearPanel()
	return object.UIView{}, nil
}

// CurrentUI returns the active view for reconnection after transport loss.
//
// Implements: J-17@1/AC-12, INC-0002/AC-01.
func (s *Service) CurrentUI() object.UIView {
	s.mu.Lock()
	defer s.mu.Unlock()
	// Expire a lost owner before the HTTP layer checks the event revision.
	s.settingsActive()
	return s.currentUI()
}

// currentUI stamps a detached view while the service owns the runtime.
//
// Implements: J-17@1/AC-09, INC-0002/AC-01, INC-0002/AC-05, J-19@1/AC-15.
func (s *Service) currentUI() object.UIView {
	v, _ := object.PanelView(s.panel)
	if v.ID != 0 {
		v.Version = s.uiVersion
		v.Nested = len(s.parents) != 0
		if w := s.fileWrite; s.state.Application && w != nil && w.verifiedUI && !v.Nested {
			v.WriteID, v.WritePath, v.WriteReplace, v.WriteDirectory = w.ID, w.Path, w.Replace, w.Directory
		}
		s.applyCapabilities(&v, 0)
	}
	return v
}

// applyCapabilities hides unavailable actions in a detached view and checks the requested target.
//
// Implements: INC-0002/AC-05.
func (s *Service) applyCapabilities(view *object.UIView, target object.ID) bool {
	if s.adapterError == nil && len(s.activeAgents()) > 0 {
		return true
	}
	return hideAgentButtons(view, target)
}

// hideAgentButtons preserves explicit visibility on the live controls for later refreshes.
//
// Implements: INC-0002/AC-05.
func hideAgentButtons(view *object.UIView, target object.ID) bool {
	if view.RequiresAgent {
		view.Hidden = true
		if view.ID == target {
			return false
		}
	}
	for i := range view.Children {
		if !hideAgentButtons(&view.Children[i], target) {
			return false
		}
	}
	return true
}

// SetDirect selects automatic saving for the startup project.
//
// Implements: J-17@1/AC-11.
func (s *Service) SetDirect() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.panel == nil && s.runner == nil && s.project != nil {
		s.direct = true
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
// Implements: J-16@2/AC-11, J-16@4/AC-17, J-17@1/AC-09, J-17@1/AC-10, J-17@1/AC-11, J-17@1/AC-12, J-17@1/AC-15, INC-0002/AC-01, INC-0002/AC-05, J-20@1/AC-11, J-20@1/AC-01, J-20@1/AC-15, J-20@1/AC-17.
func (s *Service) DispatchUIProgress(ctx context.Context, panel, control object.ID, selection string, values map[object.ID]string, publish func(object.UIView) error) (_ object.UIView, problem error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settingsActive() {
		return object.UIView{}, errSettingsBusy
	}
	view, ok := object.PanelView(s.panel)
	if !ok || view.ID != panel {
		return object.UIView{}, errors.New("the interface is no longer active")
	}
	if !s.applyCapabilities(&view, control) {
		return object.UIView{}, errors.New("this action requires a configured ACP agent")
	}
	ctx, recorder := s.beginDiagnostics(ctx, fmt.Sprintf("Callback %d · control %d", panel, control))
	if recorder != nil {
		defer func() { s.history.Add(recorder.Finish(problem)) }()
	}
	rt := s.project.Runtime()
	block, args, err := rt.UIAction(s.panel, control, selection, values)
	if err != nil {
		return object.UIView{}, err
	}
	priorDirty := s.state.Dirty
	s.uiVersion++
	restore := []func(){object.UIRollback(s.panel)}
	for _, p := range s.parents {
		restore = append(restore, object.UIRollback(p))
	}
	ctx, cancel := context.WithTimeout(context.WithValue(ctx, object.DirectUIKey{}, s.direct), 90*time.Second)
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
			v.Version = s.uiVersion
			v.Nested = len(s.parents) != 0
			s.applyCapabilities(&v, 0)
			return publish(v)
		}
		return nil
	}
	defaultHandle, complete, _ := s.defaultModel()
	access.ModelIdentity = s.modelIdentity(defaultHandle)
	access.SelectModel = func(h object.ModelHandle) (smalltalk.TextCompletion, error) {
		stream, err := s.providerCompletion(h.Connection, h.Model)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, text string) (string, error) { return stream(ctx, text, nil) }, nil
	}
	result, err := smalltalk.InvokeUIBlock(ctx, rt, block, args, files, complete, access,
		smalltalk.TranscriptOutput{Append: s.appendTranscript, Clear: s.clearTranscript})
	if err == nil {
		err = ctx.Err()
	}
	child, isPanel := object.PanelView(result)
	push := isPanel && result != s.panel && s.state.Application
	if push && (child.Application || len(s.parents) >= 8 || slices.Contains(s.parents, result)) {
		err = errors.New("invalid nested dialog")
	}
	closeRequested, saveRequested := object.TakeUIRequests(s.panel)
	for _, parent := range s.parents {
		if closeParent, saveParent := object.TakeUIRequests(parent); closeParent || saveParent {
			err = errors.New("only the top dialog can request save or close")
		}
	}
	if err = s.finishUI(edits, rollback, previousWrite, err); err != nil {
		s.state.Dirty = priorDirty
		for _, undo := range restore {
			undo()
		}
		if !s.state.Application {
			s.clearPanel()
		}
		return object.UIView{}, err
	}
	if s.state.Application && !s.direct {
		s.state.Dirty = priorDirty
	}
	if closeRequested {
		return s.closeOwned(panel)
	}
	if saveRequested && s.direct {
		if err := s.saveOwned(); err != nil {
			return object.UIView{}, err
		}
	}
	if push {
		s.parents = append(s.parents, s.panel)
		s.panel = result
	}
	return s.currentUI(), nil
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
// Implements: J-14@1/AC-07, J-17@1/AC-14, J-17@1/AC-15, J-17@1/AC-16, J-17@1/AC-17, J-17@1/AC-22, INC-0002/AC-05, J-17@3/AC-25, J-18@1/AC-04, J-18@1/AC-05, J-18@1/AC-06, J-18@1/AC-17.
func uiClassReferences() []ClassRevision {
	return []ClassRevision{
		{Class: "UI", Superclass: "Object", Builtin: true, Methods: fileReferences("UI",
			[]string{"appearance", "enable", "disable", "show", "hide", "text: label", "foreground: color", "background: color"})},
		{Class: "UIPanel", Superclass: "UI", Builtin: true, Methods: fileReferences("UIPanel",
			[]string{"layout", "application", "direct", "close", "save", "refresh", "paddingX: horizontal y: vertical", "columns: columns rows: rows", "add: control column: column row: row width: width height: height"})},
		{Class: "UITable", Superclass: "UI", Builtin: true, Methods: fileReferences("UITable", []string{"rows", "headers: fields", "addRow: fields", "column: index align: direction format: block", "addRow: fields formats: blocks alignments: directions", "replaceRow: index with: fields", "clearRows", "onSelect: block"})},
		{Class: "UITextArea", Superclass: "UI", Builtin: true, Methods: fileReferences("UITextArea", []string{"accessing", "value", "value: text", "onChange: block"})},
		{Class: "UISource", Superclass: "UI", Builtin: true, Methods: fileReferences("UISource", []string{"accessing", "value", "value: source", "onChange: block"})},
		{Class: "UICheckbox", Superclass: "UI", Builtin: true, Methods: fileReferences("UICheckbox", []string{"accessing", "value", "value: stateString", "onChange: block"})},
		{Class: "UITabs", Superclass: "UI", Builtin: true, Methods: fileReferences("UITabs", []string{"accessing", "addPage: aPanel", "value: title", "addItem: label", "value", "onSelect: block"})},
		{Class: "UIDropdown", Superclass: "UI", Builtin: true, Methods: fileReferences("UIDropdown", []string{"items", "value", "value: item", "addItem: label", "onSelect: block"})},
		{Class: "UIMenu", Superclass: "UI", Builtin: true, Methods: fileReferences("UIMenu", []string{"accessing", "addItem: label", "value", "value: item", "onSelect: block"})},
		{Class: "UITree", Superclass: "UI", Builtin: true, Methods: fileReferences("UITree", []string{"accessing", "addItem: path", "value", "value: path", "onSelect: block"})},
		{Class: "UIRadio", Superclass: "UI", Builtin: true, Methods: fileReferences("UIRadio", []string{"accessing", "addItem: label", "value", "value: item", "onSelect: block"})},
		{Class: "UILabel", Superclass: "UI", Builtin: true, Methods: fileReferences("UILabel", []string{"accessing", "text: label"})},
		{Class: "UIStatus", Superclass: "UI", Builtin: true, Methods: fileReferences("UIStatus", []string{"accessing", "text: label"})},
		{Class: "UIMarkdown", Superclass: "UI", Builtin: true, Methods: fileReferences("UIMarkdown", []string{"accessing", "text: markdown"})},
		{Class: "UIMermaid", Superclass: "UI", Builtin: true, Methods: fileReferences("UIMermaid", []string{"accessing", "text: diagramSource"})},
		{Class: "UITextInput", Superclass: "UI", Builtin: true, Methods: fileReferences("UITextInput",
			[]string{"accessing", "value", "value: text", "onChange: block"})},
		{Class: "UIButton", Superclass: "UI", Builtin: true, Methods: fileReferences("UIButton",
			[]string{"availability", "requires: capability"}, []string{"events", "onAction: block"})},
		{Class: "UIList", Superclass: "UI", Builtin: true, Methods: fileReferences("UIList",
			[]string{"items", "addItem: label", "value", "value: item"}, []string{"events", "onSelect: block"})},
		{Class: "UITextOutput", Superclass: "UI", Builtin: true, Methods: fileReferences("UITextOutput", []string{"accessing", "text: output"})},
		{Class: "UIIndicator", Superclass: "UI", Builtin: true, Methods: fileReferences("UIIndicator", []string{"accessing", "text: status"})},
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
// Implements: J-16@4/AC-17, J-17@1/AC-10, J-17@1/AC-12, INC-0002/AC-01.
func (s *Service) clearPanel() {
	s.endSettings()
	s.panelAgents.Close()
	s.panelAgents = nil
	s.panel = nil
	s.parents = nil
	s.state.Application = false
}
