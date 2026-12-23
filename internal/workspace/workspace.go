// Package workspace coordinates exclusive project access independently of HTTP.
//
// Implements: J-05@1.
package workspace

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

var (
	ErrClosed    = errors.New("workspace is shut down")
	ErrNoProject = errors.New("no project is open")
	ErrOpen      = errors.New("close the current project first")
	ErrDirty     = errors.New("project has staged changes; save or explicitly discard them")
	ErrBusy      = errors.New("project is borrowed; release execution before project access")
)

// State describes service-owned metadata without accessing a borrowed project.
// Dirty describes staged project state, not browser editing buffers.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07, J-11@3/AC-13, J-17@1/AC-09.
type State struct {
	DataDirectory string
	Path          string
	ID            string
	Dirty         bool
	Application   bool
	Borrowed      bool
	Closed        bool
}

// Service serializes project operations and runner ownership transitions.
// Trusted task callbacks must not call service methods or close the project.
// Bindings and callback implementations must obey the native host contracts.
//
// Implements: J-05@1/AC-02, J-05@1/AC-07, J-09@1/AC-01, J-09@1/AC-04, J-11@3/AC-14, J-13@1/AC-05, J-13@1/AC-07, J-14@1/AC-07, J-16@4/AC-17, J-17@1/AC-09, J-17@1/AC-10, INC-0002/AC-01, J-20@1/AC-01, J-20@1/AC-03.
type Service struct {
	history                     diagnostics.History
	diagnosticEnv               []string
	recording                   *diagnostics.Recorder
	capability                  string
	directDetails               bool
	settings                    *settingsDialog
	adapters                    []acp.Adapter
	adapterError                error
	panelAgents                 *smalltalk.AgentScope
	panel                       *object.Object
	parents                     []*object.Object
	direct                      bool
	uiVersion                   uint64
	projectFileDirectories      bool
	model                       string
	providers                   providerRegistry
	complete                    smalltalk.TextCompletion
	stream                      StreamingCompletion
	modelRun                    bool
	savedExecutions             []SavedExecution
	borrowedCatalog             Navigation
	mu                          sync.Mutex
	bindings                    object.Bindings
	builder                     project.BindingBuilder
	project                     *project.Project
	runner                      *agent.Runner
	run                         *agent.Run
	runCancel                   context.CancelFunc
	sourceRollback              func()
	state                       State
	observation                 sync.Mutex
	preview                     *object.PreviewNode
	result                      *object.Object
	trace                       []string
	completions                 []CompletionReference
	modelOutput                 strings.Builder
	briefEdits                  *briefEdits
	learningInput               *learningInput
	learningName, learningState string
	learningRun                 time.Time
	learningRevision            int
	learningSkippedRun          time.Time
	learningSkippedBrief        agent.Reference
	learningCancel              context.CancelFunc
	pendingLearned              *learnedRevision
	transcript                  strings.Builder
	transcriptFull              bool
	fileWrite                   *fileWrite
}

// New creates a workspace with a copied trusted native binding registry.
//
// Implements: J-05@1/AC-02, J-16@4/AC-15.
func New(bindings object.Bindings) *Service {
	copy := make(object.Bindings, len(bindings))
	for key, value := range bindings {
		copy[key] = value
	}
	adapters, err := acp.Config()
	return &Service{bindings: copy, adapters: adapters, adapterError: err}
}

// NewWithSourceExecution creates a service that reconstructs versioned source methods before project restore.
//
// Implements: J-06@1/AC-03, J-06@1/AC-08.
func NewWithSourceExecution(bindings object.Bindings) *Service {
	s := New(bindings)
	s.builder = buildSourceBindings
	return s
}

// buildSourceBindings converts detached project revisions into interpreter source bindings.
//
// Implements: J-06@1/AC-08.
func buildSourceBindings(revisions []project.Revision) (object.Bindings, error) {
	sourceRevisions := make([]smalltalk.Revision, len(revisions))
	for i, revision := range revisions {
		sourceRevisions[i] = smalltalk.Revision{Kind: revision.Kind, Identifier: revision.Identifier, Version: revision.Version, Text: revision.Text}
	}
	return smalltalk.BuildBindings(sourceRevisions)
}

// Snapshot returns copied workspace metadata and never reads the project.
//
// Implements: J-05@1/AC-07, J-17@1/AC-09.
func (s *Service) Snapshot() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// access rejects operations when project access is unavailable under the lock.
//
// Implements: J-05@1/AC-02, J-05@1/AC-07, J-17@1/AC-09.
func (s *Service) access() error {
	if s.state.Closed {
		return ErrClosed
	}
	if s.runner != nil || s.state.Application {
		return ErrBusy
	}
	if s.project == nil {
		return ErrNoProject
	}
	return nil
}

// UseProjectFileDirectories configures private fallback directories for daemon projects.
//
// Implements: J-14@1/AC-01.
func (s *Service) UseProjectFileDirectories() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projectFileDirectories = true
}

// Open opens or exclusively creates one project without replacing an existing one.
// Failure leaves the current workspace state unchanged.
//
// Implements: J-05@1/AC-02, J-10@1/AC-04, J-11@3/AC-13, J-14@1/AC-01, J-17@1/AC-09.
func (s *Service) Open(path string, create bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return ErrClosed
	}
	if s.runner != nil || s.state.Application {
		return ErrBusy
	}
	if s.project != nil {
		return ErrOpen
	}
	var p *project.Project
	var err error
	if create {
		if s.builder != nil {
			p, err = project.CreateWithBindingBuilder(path, s.bindings, s.builder)
		} else {
			p, err = project.Create(path, s.bindings)
		}
	} else {
		if s.builder != nil {
			p, err = project.OpenWithBindingBuilder(path, s.bindings, s.builder)
		} else {
			p, err = project.Open(path, s.bindings)
		}
	}
	if err != nil {
		return err
	}
	state := State{Path: path, ID: p.ID()}
	if value, ok := p.Root(dataDirectoryRoot); ok {
		state.DataDirectory, _ = value.Text()
	} else if s.projectFileDirectories {
		state.DataDirectory, err = projectFilesDirectory(path)
		if err != nil {
			return errors.Join(err, p.Close())
		}
	}
	s.project = p
	s.run = nil
	s.state = state
	s.captureSavedExecutions()
	return nil
}

// CopySavedProject creates an independent copy from the source's committed state.
//
// Implements: J-14@1/AC-05, J-17@1/AC-09, J-17@1/AC-13.
func (s *Service) CopySavedProject(source, destination string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return ErrClosed
	}
	if s.state.Application {
		return ErrBusy
	}
	var openSource *project.Project
	if s.project != nil && source == s.state.Path {
		openSource = s.project
	}
	return project.CopySaved(source, destination, openSource, s.bindings, s.builder, rebindExecutionScopes)
}

// Stage adds an immutable definition revision without committing storage.
// An identical existing revision is a no-op, including its dirty-state effect.
//
// Implements: J-05@1/AC-04, J-05@1/AC-07, J-08@1/AC-01, J-14@1/AC-03.
func (s *Service) Stage(revision project.Revision) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if err := s.validateStage(revision); err != nil {
		return err
	}
	if revision.Kind == "brief" || revision.Kind == "context" {
		if !validBriefTitle(revision.Identifier) {
			return errors.New("invalid Brief title")
		}
		title := revision.Identifier
		revision.Identifier = activeBriefID(s.project, title)
		if revision.Identifier == "" {
			return s.importBriefLocked(BriefFile{Learn: false, Revisions: []BriefFileText{
				{Number: revision.Version, Text: revision.Text},
			}}, title, "")
		}
	}
	return s.putStage(revision)
}

// validateStage checks source ownership and layout while the service owns the project.
//
// Implements: J-08@1/AC-01, J-10@2/AC-09, J-11@1/AC-01, J-16@1/AC-03, J-19@2/AC-18, J-20@2/AC-19.
func (s *Service) validateStage(revision project.Revision) error {
	if (revision.Kind == "brief" || revision.Kind == "context") && (!utf8.ValidString(revision.Identifier) || !utf8.ValidString(revision.Text) || len(revision.Text) > smalltalk.MaxSource) {
		return errors.New("Brief requires UTF-8 text within the source size limit")
	}
	if revision.Kind == "query" {
		if revision.Text == deletedClassRevision {
			return errors.New("use the class deletion action to delete a class")
		}
		definition, source, err := smalltalk.Decode(revision.Text)
		if err != nil {
			return err
		}
		if source {
			if parent, exists := s.project.Runtime().Class(definition.Superclass); exists && !parent.CanSubclass() {
				return fmt.Errorf("class %s cannot be subclassed", definition.Superclass)
			}
			layouts := map[string]smalltalk.Definition{definition.Class: definition}
			versions := map[string]int{definition.Class: revision.Version}
			for _, existing := range s.project.Revisions() {
				if existing.Kind != "query" || (existing.Identifier == revision.Identifier && existing.Version == revision.Version) {
					continue
				}
				other, ok, decodeErr := smalltalk.Decode(existing.Text)
				if decodeErr != nil {
					return decodeErr
				}
				if ok && other.Class == definition.Class && existing.Identifier != revision.Identifier {
					return errors.New("class name is already owned by another query")
				}
				if ok && other.Class == definition.Class && existing.Version < revision.Version {
					for _, name := range other.ClassVariables {
						if !slices.Contains(definition.ClassVariables, name) {
							return fmt.Errorf("cannot remove class variable %s", name)
						}
					}
				}
				if !ok {
					continue
				}
				if existing.Version > versions[other.Class] {
					versions[other.Class] = existing.Version
					layouts[other.Class] = other
				}
				if other.Class != definition.Class {
					continue
				}
				before, after := other, definition
				if existing.Version > revision.Version {
					before, after = after, before
				}
				if !smalltalk.RetainsSlots(before.Slots, after.Slots) {
					return errors.New("cannot remove or rename staged instance variables")
				}
				if other.Superclass != definition.Superclass {
					return errors.New("cannot change a staged superclass")
				}
			}
			return validateSlotHierarchy(layouts, definition.Class)
		}
	}
	return nil
}

// putStage stores a validated revision and updates the dirty state when it changes.
//
// Implements: J-05@1/AC-04, J-10@2/AC-09.
func (s *Service) putStage(revision project.Revision) error {
	previous, exists := s.project.Revision(revision.Kind, revision.Identifier, revision.Version)
	if err := s.project.PutRevision(revision); err != nil {
		return err
	}
	if !exists || previous != revision {
		s.state.Dirty = true
	}
	return nil
}

// ClassRevision identifies a source class and its latest staged definition.
//
// Implements: J-06@1/AC-03, J-06@1/AC-09, J-08@1/AC-01, J-08@2/AC-05, J-16@1/AC-03.
type ClassRevision struct {
	ClassVariables                []string
	Class, Superclass, Identifier string
	Version                       int
	Builtin, CanSubclass          bool
	Methods                       []object.MethodReference
}

// Classes returns detached class metadata without exposing live project objects.
//
// Implements: J-06@1/AC-03, J-06@1/AC-09, J-08@1/AC-01, J-08@2/AC-05, J-10@6/AC-18, J-11@1/AC-05, J-11@3/AC-13, J-11@6/AC-20, J-12@1/AC-05, J-12@1/AC-06, J-13@1/AC-08, J-13@1/AC-09, J-14@1/AC-07, J-16@1, J-16@4/AC-16, J-16@5/AC-19, J-16@14/AC-51, J-17@1/AC-01, J-17@1/AC-02, J-17@1/AC-03, J-17@1/AC-04, J-17@1/AC-05, J-17@1/AC-07, J-17@1/AC-22, J-17@3/AC-25, J-17@4/AC-26, J-19@1/AC-01.
func (s *Service) Classes() ([]ClassRevision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	return s.browserClasses()
}

// browserClasses includes reserved service names while the caller owns the service lock.
//
// Implements: J-19@1/AC-13, J-19@1/AC-01, J-20@1/AC-09.
func (s *Service) browserClasses() ([]ClassRevision, error) {
	classes, err := s.classes()
	if err != nil {
		return nil, err
	}
	for i := range classes {
		classes[i].CanSubclass = true
	}
	for _, c := range s.project.Runtime().BuiltinClasses() {
		entry := ClassRevision{Class: c.Name(), Builtin: true, CanSubclass: c.CanSubclass(), Methods: c.BuiltinMethods()}
		entry.Methods = append(entry.Methods, formatHelp(entry.Class)...)
		switch entry.Class {
		case "Character":
			entry.Methods = append(entry.Methods, fileReferences("Character class", []string{"whitespace", "space", "lf", "cr", "tab"})...)
		case "Object":
			entry.Methods = append(entry.Methods, fileReferences("Object", []string{"printing", "printOn: stream", "printString", "asString"})...)
		case "String":
			entry.Methods = append(entry.Methods, fileReferences("String class", []string{"creation", "streamContents: block"})...)
			entry.Methods = append(entry.Methods, fileReferences("String", []string{"formatting", "format: fields"})...)
		case "Integer", "LargeInteger":
			entry.Methods = append(entry.Methods, fileReferences("Integer", []string{"printing", "printPaddedWith: character to: width", "printStringBase: base"})...)
		}
		if entry.Class == "Number" {
			entry.Methods = append(entry.Methods, fileReferences("Number", []string{"printing", "printShowingDecimalPlaces: count"})...)
		}
		if entry.Class == "Object" {
			entry.Methods = append(entry.Methods,
				object.MethodReference{Protocol: "project roots", Selector: "assignRoot:", Header: "assignRoot: aSymbol", Owner: "Object", Description: "Bind the receiver once under a project root name. Read it by name in Smalltalk source."},
				object.MethodReference{Protocol: "project roots", Selector: "rootAt:", Header: "rootAt: aSymbol", Owner: "Object class", Description: "Explicitly look up a project root by name."},
			)
		}
		if parent := c.Superclass(); parent != nil {
			entry.Superclass = parent.Name()
		}
		classes = append(classes, entry)
	}
	for _, entry := range []ClassRevision{
		{Class: "DataSource", Builtin: true},
		{Class: "Stream", Superclass: "Object", Builtin: true, Methods: fileReferences("Stream", []string{"positioning", "position", "position: offset", "reset"}, []string{"accessing", "contents", "close"})},
		{Class: "WriteStream", Superclass: "Stream", Builtin: true, Methods: append(fileReferences("WriteStream class", []string{"creation", "new"}), fileReferences("WriteStream", []string{"writing", "print: object", "nextPut: character", "nextPutAll: text", "cr", "lf", "crlf", "space", "tab"})...)},
		{Class: "ReadStream", Superclass: "Stream", Builtin: true, Methods: append(fileReferences("ReadStream class", []string{"creation", "on: aString"}), fileReferences("ReadStream", []string{"reading", "next", "next: count", "peek", "upTo: delimiter", "upToEnd", "contents", "atEnd"}, []string{"positioning", "position", "position: offset", "reset"}, []string{"closing", "close"})...)},
		{Class: "FileStream", Superclass: "Stream", Builtin: true, Methods: fileReferences("FileStream",
			[]string{"reading", "next", "next: count", "peek", "upTo: delimiter", "upToEnd", "contents", "atEnd"},
			[]string{"positioning", "position", "position: offset", "reset"},
			[]string{"writing", "nextPut: character", "nextPutAll: text", "print: object", "cr", "lf", "crlf", "space", "tab"},
			[]string{"closing", "close"},
		)},
		{Class: "FileSystem", Builtin: true, Methods: append(fileReferences("FileSystem",
			[]string{"navigation", "/ relativePath", "parent", "basename", "children"},
			[]string{"testing", "exists", "isDirectory", "isFile"},
			[]string{"directories", "createDirectory", "ensureCreateDirectory"},
			[]string{"streams", "readStream", "writeStream", "readStreamDo: block", "writeStreamDo: block"},
		),
			object.MethodReference{Protocol: "accessing", Selector: "workingDirectory", Header: "workingDirectory", Owner: "FileSystem class", Description: "Return the project data directory reference."},
			object.MethodReference{Protocol: "compatibility", Selector: "readText:", Header: "readText: aRelativePath", Owner: "FileSystem class", Description: "Read a UTF-8 file from the project data directory."},
			object.MethodReference{Protocol: "compatibility", Selector: "writeText:contents:", Header: "writeText: aRelativePath contents: aString", Owner: "FileSystem class", Description: "Propose a UTF-8 write for approval after execution."},
		)},
		{Class: "MCP", Superclass: "Object", Builtin: true, Methods: append(fileReferences("MCP class", []string{"connections", "connectionNamed: aName"}), fileReferences("MCP", []string{"connections", "tools", "toolNames", "descriptionFor: aToolName", "inputSchemaFor: aToolName", "inputSchemaFor: aToolName ifUnavailable: aBlock", "callTool: aToolName arguments: aDictionary"})...)},
		{Class: "Agents", Superclass: "Object", Builtin: true, Methods: fileReferences("Agents class", []string{"selection", "choose: aSymbol"})},
		{Class: "Agent", Superclass: "Object", Builtin: true, Methods: fileReferences("Agent class", []string{"ACP", "complete: aPrompt", "complete: aPrompt ifUnavailable: block", "newSession", "isConfigured"})},
		{Class: "AgentSession", Superclass: "Object", Builtin: true, Methods: fileReferences("AgentSession", []string{"ACP", "complete: aPrompt", "close"})},
		{Class: "Model", Superclass: "Object", Builtin: true, Methods: []object.MethodReference{{
			Protocol: "completion", Selector: "complete:", Header: "complete: aPrompt", Owner: "Model class",
			Description: "Return the model reply as a String. Accepts a String or a composed Prompt.",
		}}},
		{Class: "Models", Superclass: "Object", Builtin: true, Methods: []object.MethodReference{{
			Protocol: "selection", Selector: "choose:model:", Header: "choose: connectionID model: modelID", Owner: "Models class",
		}}},
		{Class: "Prompt", Superclass: "Object", Builtin: true, Methods: []object.MethodReference{
			{Protocol: "creation", Selector: "new", Header: "new", Owner: "Prompt class"},
			{Protocol: "composition", Selector: "task:", Header: "task: instructions", Owner: "Prompt"},
			{Protocol: "composition", Selector: "input:text:", Header: "input: aName text: aString", Owner: "Prompt"},
			{Protocol: "composition", Selector: "output:", Header: "output: aFormat", Owner: "Prompt"},
			{Protocol: "composition", Selector: "rule:", Header: "rule: aString", Owner: "Prompt"},
			{Protocol: "composition", Selector: "brief:", Header: "brief: aName", Owner: "Prompt"},
			{Protocol: "composition", Selector: "brief:improving:", Header: "brief: aName improving: anInstruction", Owner: "Prompt"},
			{Protocol: "composition", Selector: "brief:revision:", Header: "brief: aName revision: aVersion", Owner: "Prompt"},
			{Protocol: "accessing", Selector: "documentJSON", Header: "documentJSON", Owner: "Prompt class"},
		}},
		{Class: "Briefs", Superclass: "Object", Builtin: true, Methods: []object.MethodReference{
			{Protocol: "editing", Selector: "add:contents:", Header: "add: aName contents: aString", Owner: "Briefs class"},
			{Protocol: "editing", Selector: "update:content:", Header: "update: aName content: aBlock", Owner: "Briefs class"},
		}},

		{Class: "Net", Superclass: "Object", Builtin: true},
		{Class: "HTTPClient", Superclass: "Net", Builtin: true, Methods: fileReferences("HTTPClient class", []string{"requests", "get: url", "request: method url: url body: text"})},
		{Class: "HTTPServer", Superclass: "Net", Builtin: true, Methods: fileReferences("HTTPServer class", []string{"serving", "on: port do: block"})},
		{Class: "Diagnostics", Superclass: "Object", Builtin: true, Methods: []object.MethodReference{
			{Protocol: "inspection", Selector: "inspect:", Header: "inspect: aValue", Owner: "Diagnostics class", Description: "Capture a read-only snapshot in the execution history and return the original value. With diagnostics disabled, simply return the value."},
			{Protocol: "inspection", Selector: "inspect:named:", Header: "inspect: aValue named: aString", Owner: "Diagnostics class", Description: "Label the snapshot with a String. Return the original value without pausing or writing to Transcript."},
		}},
		{Class: "Transcript", Builtin: true, Methods: []object.MethodReference{
			{Protocol: "output", Selector: "show:", Header: "show: aString", Owner: "Transcript class", Description: "Append a String."},
			{Protocol: "output", Selector: "cr", Header: "cr", Owner: "Transcript class", Description: "Append a line break."},
			{Protocol: "output", Selector: "tab", Header: "tab", Owner: "Transcript class", Description: "Append a horizontal tab."},
			{Protocol: "output", Selector: "space", Header: "space", Owner: "Transcript class", Description: "Append a space."},
			{Protocol: "output", Selector: "clear", Header: "clear", Owner: "Transcript class", Description: "Clear the current run's output."},
		}},
	} {
		if class, exists := s.project.Runtime().Class(entry.Class); exists && class.IsDataSourceService() {
			entry.Superclass = class.Superclass().Name()
		}
		// A project definition with this name takes precedence in source dispatch.
		if !slices.ContainsFunc(classes, func(class ClassRevision) bool { return class.Class == entry.Class }) {
			classes = append(classes, entry)
		}
	}
	classes = append(classes, uiClassReferences()...)
	describeServices(classes)
	return classes, nil
}

const deletedClassRevision = "smalltalk-ai/deleted-class/v1"

// classes reads the latest source class revisions while the service lock is held.
//
// Implements: J-06@1/AC-03, J-06@1/AC-09.
func (s *Service) classes() ([]ClassRevision, error) {
	return sourceClasses(s.project.Revisions())
}

// sourceClasses resolves the latest visible source revision per class.
//
// Implements: J-06@1/AC-03, J-10@2/AC-09, J-10@4/AC-15, J-16@1/AC-03.
func sourceClasses(revisions []project.Revision) ([]ClassRevision, error) {
	latest := map[string]ClassRevision{}
	deleted := map[string]int{}
	for _, revision := range revisions {
		if revision.Kind != "query" {
			continue
		}
		if revision.Text == deletedClassRevision {
			deleted[revision.Identifier] = max(deleted[revision.Identifier], revision.Version)
			continue
		}
		definition, source, err := smalltalk.Decode(revision.Text)
		if err != nil {
			return nil, err
		}
		if source && revision.Version > latest[definition.Class].Version {
			entry := ClassRevision{ClassVariables: definition.ClassVariables, Class: definition.Class, Superclass: definition.Superclass, Identifier: revision.Identifier, Version: revision.Version}
			for _, method := range definition.Methods {
				entry.Methods = append(entry.Methods, object.MethodReference{
					Selector: method.Selector, Protocol: method.Protocol, Owner: definition.Class,
				})
			}
			latest[definition.Class] = entry
		}
	}
	for name, class := range latest {
		if deleted[class.Identifier] > class.Version {
			delete(latest, name)
		}
	}
	classes := make([]ClassRevision, 0, len(latest))
	for _, class := range latest {
		classes = append(classes, class)
	}
	slices.SortFunc(classes, func(a, b ClassRevision) int {
		return strings.Compare(a.Class, b.Class)
	})
	return classes, nil
}

// DeleteClass stages a deletion revision while preserving historical definitions and instances.
//
// Implements: J-06@1/AC-03, J-06@1/AC-09.
func (s *Service) DeleteClass(identifier string, version int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return "", err
	}
	classes, err := s.classes()
	if err != nil {
		return "", err
	}
	for _, class := range classes {
		if class.Identifier != identifier || class.Version != version {
			continue
		}
		for _, child := range classes {
			if child.Superclass == class.Class {
				return "", fmt.Errorf("delete subclass %s first", child.Class)
			}
		}
		for _, revision := range s.project.Revisions() {
			if revision.Kind == "query" && revision.Identifier == identifier {
				version = max(version, revision.Version)
			}
		}
		if err := s.project.PutRevision(project.Revision{
			Kind: "query", Identifier: identifier, Version: version + 1, Text: deletedClassRevision,
		}); err != nil {
			return "", err
		}
		s.state.Dirty = true
		return class.Class, nil
	}
	return "", errors.New("class changed or no longer exists; reload it before deleting")
}

// validateSlotHierarchy checks both directions of a staged inheritance chain,
// including descendants that have never been instantiated.
//
// Implements: J-19@2/AC-18.
func validateSlotHierarchy(layouts map[string]smalltalk.Definition, changed string) error {
	for _, child := range layouts {
		seen := map[string]bool{}
		for name := child.Superclass; name != "" && !seen[name]; {
			seen[name] = true
			parent, ok := layouts[name]
			if !ok {
				break
			}
			if child.Class == changed || parent.Class == changed {
				for _, group := range [][]string{child.Slots, child.ClassVariables} {
					for _, slot := range group {
						if slices.Contains(parent.Slots, slot) || slices.Contains(parent.ClassVariables, slot) {
							return fmt.Errorf("variable %s in %s conflicts with %s", slot, child.Class, parent.Class)
						}
					}
				}
			}
			name = parent.Superclass
		}
	}
	return nil
}

// Revision returns an immutable definition value only while service ownership holds.
//
// Implements: J-05@1/AC-04, J-05@1/AC-07, J-14@1/AC-03.
func (s *Service) Revision(kind, identifier string, version int) (project.Revision, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return project.Revision{}, false, err
	}
	id := identifier
	if (kind == "brief" || kind == "context") && !strings.HasPrefix(identifier, importedBriefPrefix) {
		id = activeBriefID(s.project, identifier)
	}
	revision, exists := s.project.Revision(kind, id, version)
	if exists {
		revision.Identifier = identifier
	}
	return revision, exists, nil
}

// Save durably commits project changes and clears dirty state only on success.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07, J-10@1/AC-04, J-17@1/AC-09, J-17@1/AC-11.
func (s *Service) Save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	return s.saveOwned()
}

// saveOwned commits a verified boundary while the workspace lock is held.
//
// Implements: J-17@1/AC-11, J-17@1/AC-12.
func (s *Service) saveOwned() error {
	if err := s.project.Save(); err != nil {
		return err
	}
	s.captureSavedExecutions()
	s.state.Dirty = false
	return nil
}

// Close releases the project without saving and requires explicit staged discard.
//
// Implements: J-05@1/AC-02, J-05@1/AC-04, J-05@1/AC-07, J-10@1/AC-05, J-14@1/AC-07, J-16@4/AC-17, J-17@1/AC-09, J-17@1/AC-10, J-20@1/AC-03.
func (s *Service) Close(discard bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if s.state.Dirty && !discard {
		return ErrDirty
	}
	if s.learningCancel != nil {
		s.learningCancel()
	}
	s.learningName, s.learningState, s.pendingLearned = "", "", nil
	err := s.project.Close()
	s.project = nil
	s.history.Clear()
	s.diagnosticEnv = nil
	s.directDetails = false
	s.direct = false
	s.clearPanel()
	s.savedExecutions = nil
	s.run = nil
	s.clearSourceObservation()
	s.state = State{}
	return err
}

// Start borrows the project for native execution with fixed bounded capacity.
// The service supplies the project handle; callers supply only exact definitions
// and trusted callbacks. No source text is interpreted.
//
// Implements: J-05@1/AC-07, J-10@1/AC-05, J-14@1/AC-07, J-16@4/AC-17.
func (s *Service) Start(ctx context.Context, agentRef, queryRef agent.Reference, task agent.Task, verify agent.Verifier) (*agent.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	catalog := s.navigation()
	runner, err := agent.New(agent.Config{Workers: 1, Queue: 1}, s.project)
	if err != nil {
		return nil, err
	}
	run, err := runner.Submit(ctx, agent.Request{Project: s.project, Agent: agentRef, Query: queryRef, Task: task, Verify: verify})
	if err != nil {
		runner.Shutdown()
		return nil, err
	}
	s.clearPanel()
	s.clearSourceObservation()
	s.run = run
	s.modelRun = false
	s.borrowedCatalog = catalog
	s.runner = runner
	s.state.Borrowed = true
	return run, nil
}

// StartSource submits the exact staged source and execution-agent revisions through J-04 with a service-owned deadline.
// Browser request and event-stream lifetimes do not control this execution context.
//
// Implements: J-06@1/AC-04, J-06@1/AC-05, J-06@1/AC-06, J-08@3/AC-06, J-09@1/AC-01, J-09@1/AC-03, J-09@1/AC-04, J-10@1/AC-05, J-10@2/AC-09, J-10@5/AC-17.
func (s *Service) StartSource(agentRef, queryRef agent.Reference) (*agent.Run, error) {
	return s.StartSourceWithInputs(agentRef, queryRef, agent.Reference{}, "")
}

// StartSourceWithInputs resolves an optional Brief and named document input while owning the project.
//
// Implements: J-11@1/AC-02, J-11@1/AC-03, J-11@1/AC-09, J-11@3/AC-13.
func (s *Service) StartSourceWithInputs(agentRef, queryRef, selection agent.Reference, inputRoot string) (*agent.Run, error) {
	var selections []agent.Reference
	if selection != (agent.Reference{}) {
		selections = []agent.Reference{selection}
	}
	return s.StartSourceWithBriefs(agentRef, queryRef, selections, inputRoot)
}

// StartSourceWithBriefs resolves ordered Brief selections and a document input.
//
// Implements: J-11@6/AC-18, J-11@6/AC-20, J-12@1/AC-05, J-12@1/AC-06, J-12@1/AC-09.
func (s *Service) StartSourceWithBriefs(agentRef, queryRef agent.Reference, selections []agent.Reference, inputRoot string) (*agent.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.startSource(agentRef, queryRef, selections, inputRoot, "", "")
}

// startSource submits a transient expression, staged expression or entry method under the service lock.
//
// Implements: J-12@1/AC-10, J-13@1/AC-05, J-13@1/AC-07, J-14@1/AC-07, J-15@1/AC-05, J-16@4/AC-16, J-17@1/AC-08, J-17@1/AC-11, J-20@1/AC-11, J-20@1/AC-01, J-20@1/AC-17, J-20@5/AC-25.
func (s *Service) startSource(agentRef, queryRef agent.Reference, selections []agent.Reference, inputRoot, entry, expression string) (*agent.Run, error) {
	if err := s.access(); err != nil {
		return nil, err
	}
	if s.builder == nil {
		return nil, errors.New("source execution is not configured")
	}
	workspace := expression != ""
	contextRevision, found := s.project.Revision("query", queryRef.Identifier, queryRef.Version)
	if !found && (!workspace || queryRef != (agent.Reference{})) {
		return nil, errors.New("exact staged source query does not exist")
	}
	agentRevision, ok := s.project.Revision("agent", agentRef.Identifier, agentRef.Version)
	if !workspace && (!ok || (agentRevision.Text != localStrategy && agentRevision.Text != modelStrategy)) {
		return nil, errors.New("exact execution agent revision is missing or unsupported")
	}
	briefs := make([]agent.Reference, 0, len(selections))
	seen := make(map[string]bool, len(selections))
	for _, selection := range selections {
		if selection.Identifier == "" || seen[selection.Identifier] {
			return nil, errors.New("select each Brief at most once")
		}
		ref, err := s.resolveBrief(selection)
		if err != nil {
			return nil, err
		}
		briefs = append(briefs, ref)
		seen[selection.Identifier] = true
	}
	var inputs []*object.Object
	if inputRoot != "" {
		input, exists := s.project.Root(inputRoot)
		if !exists || strings.HasPrefix(inputRoot, "__") {
			return nil, fmt.Errorf("input root %q does not exist", inputRoot)
		}
		// Pass durable JSON text into the run so it cannot modify the stored document.
		if content, ok := input.Text(); !ok || !utf8.ValidString(content) || !json.Valid([]byte(content)) {
			return nil, errors.New("document input root must contain UTF-8 JSON text")
		}
		inputs = append(inputs, input)
	}
	modelRun := agentRevision.Text == modelStrategy
	allowModel := modelRun || entry != "" || workspace
	deadline := 5 * time.Second
	defaultHandle, buffered, stream := s.defaultModel()
	var complete smalltalk.TextCompletion
	if allowModel {
		if !workspace && entry == "" && (buffered == nil || strings.TrimSpace(defaultHandle.Model) == "") && !s.hasProviderCredentials() {
			return nil, errors.New("configure OPENAI_API_KEY and OPENAI_MODEL before running with OpenAI")
		}
		complete = buffered
		deadline = 45 * time.Second
	}
	rollback := s.project.SourceRollback()
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), object.DirectUIKey{}, s.direct), deadline)
	origin := strings.TrimSpace("Workspace " + queryRef.Identifier)
	if entry != "" {
		origin = "Entry " + entry
	}
	ctx, recorder := s.beginDiagnostics(ctx, origin)
	s.clearPanel()
	s.clearSourceObservation()
	directory, projectPath := s.state.DataDirectory, s.state.Path
	task := func(runCtx context.Context, inv agent.Invocation) (*object.Object, error) {
		query := inv.Query
		if workspace {
			query = contextRevision
		}
		var def smalltalk.Definition
		var inheritance []string
		if query.Identifier != "" {
			var err error
			def, inheritance, err = activateSource(inv.Project, query)
			if err != nil {
				return nil, err
			}
		}
		var input *object.Object
		if len(inv.Inputs) > 0 {
			input = inv.Inputs[0]
		}
		files, closeFiles := s.runFiles(directory, projectPath)
		defer closeFiles()
		edits := newBriefEdits(inv.Project)
		selected := make([]smalltalk.BriefInput, 0, len(inv.Briefs))
		for _, revision := range inv.Briefs {
			selected = append(selected, edits.briefInput(revision))
		}
		recordCompletion := func(handle object.ModelHandle, references []object.PromptBrief) {
			if handle.Connection == "" {
				handle = defaultHandle
			}
			briefs := make([]agent.Reference, 0, len(references))
			for _, ref := range references {
				briefs = append(briefs, agent.Reference{Identifier: ref.Name, Version: ref.Version})
			}
			s.observation.Lock()
			s.completions = append(s.completions, CompletionReference{Provider: handle.Provider, Connection: handle.Connection, Model: handle.Model, Briefs: briefs})
			s.modelOutput.Reset()
			s.observation.Unlock()
		}
		if stream != nil && complete != nil {
			complete = func(ctx context.Context, prompt string) (string, error) {
				return stream(ctx, prompt, s.appendModelOutput)
			}
		}
		var learning *learningInput
		resolveMCP, closeMCP := sourceMCP(inv.Project)
		defer closeMCP(runCtx)
		access := smalltalk.PromptBriefAccess{
			ModelIdentity: s.modelIdentity(defaultHandle),
			MCP:           resolveMCP, Project: projectSource(inv.Project), Resolve: edits.resolveActive, Stage: edits.stageActive, OnCompletion: recordCompletion,
			OnReply: func(model object.ModelHandle, refs []object.PromptBrief, prompt, reply string) {
				if learning == nil {
					if model.Connection == "" {
						model = defaultHandle
					}
					learning = learningCandidate(edits, model, refs, prompt, reply)
				}
			},
		}
		if entry != "" || workspace {
			access.Agents = s.agentScope()
			access.Agents.Output = s.appendModelOutput
			defer access.Agents.Close()
		}
		if allowModel {
			access.SelectModel = func(handle object.ModelHandle) (smalltalk.TextCompletion, error) {
				stream, err := s.providerCompletion(handle.Connection, handle.Model)
				if err != nil {
					return nil, err
				}
				return func(ctx context.Context, prompt string) (string, error) {
					return stream(ctx, prompt, s.appendModelOutput)
				}, nil
			}
		}
		source := def.Workspace
		revision := fmt.Sprintf("%s@%d", inv.Query.Identifier, inv.Query.Version)
		if workspace {
			source, revision = expression, "workspace draft"
		} else if entry != "" {
			source = entry + " new run"
		}
		result, trace, err := smalltalk.ExecuteWithPromptBriefs(runCtx, inv.Project.Runtime(), source, revision, complete, smalltalk.TranscriptOutput{Append: s.appendTranscript, Clear: s.clearTranscript}, selected, input, files, access)
		if err != nil {
			s.observation.Lock()
			s.trace = append(append(inheritance, trace...), err.Error())
			if len(s.trace) > 1000 {
				s.trace = s.trace[:1000]
			}
			s.observation.Unlock()
			return nil, err
		}
		preview, err := inv.Project.Runtime().Preview(result, 200, 8, 4096)
		if err != nil {
			return nil, err
		}
		s.observation.Lock()
		s.result = result
		s.briefEdits = edits
		s.learningInput = learning
		s.preview = preview
		s.trace = append(append(inheritance, trace...), fmt.Sprintf("result %s#%d", result.Class().Name(), result.ID()))
		if len(s.trace) > 1000 {
			s.trace = s.trace[:1000]
		}
		s.observation.Unlock()
		return result, nil
	}
	verify := func(ctx context.Context, inv agent.Invocation, result *object.Object) (agent.Verdict, error) {
		if !inv.Project.Runtime().Owns(result) {
			return agent.Verdict{Findings: []string{"result belongs to another runtime"}}, nil
		}
		switch inv.Query.Identifier {
		case riskReviewExample:
			if inv.Query.Version >= 2 {
				rt := inv.Project.Runtime()
				risks, err := rt.SendContext(ctx, result, "at:", rt.String("risks"))
				if result.Class().Name() != "Dictionary" || err != nil || risks.Class().Name() != "OrderedCollection" {
					return agent.Verdict{Findings: []string{"Structured risk review must return a report Dictionary with an OrderedCollection of risks"}}, nil
				}
				break
			}
			fallthrough
		case modelExample, followUpReviewExample:
			text, ok := result.Text()
			if !ok || result.Class().Name() != "String" || strings.TrimSpace(text) == "" {
				return agent.Verdict{Findings: []string{"OpenAI ReviewNotes queries must return a nonblank String"}}, nil
			}
		case "architecture-review":
			spec, err := inv.Project.Runtime().SendContext(ctx, result, "at:", inv.Project.Runtime().String("specification"))
			if err != nil {
				return agent.Verdict{Findings: []string{err.Error()}}, nil
			}
			status, err := inv.Project.Runtime().SendContext(ctx, result, "at:", inv.Project.Runtime().String("status"))
			if err != nil {
				return agent.Verdict{Findings: []string{err.Error()}}, nil
			}
			specText, _ := spec.Text()
			statusText, _ := status.Text()
			if specText != "Example specification" || statusText != "reviewed locally" {
				return agent.Verdict{Findings: []string{"ArchitectureReview result does not match the documented example"}}, nil
			}
		}
		if err := inv.Project.ValidateSourceState(applicationRootPrefix); err != nil {
			return agent.Verdict{}, err
		}
		return agent.Verdict{Passed: true, Findings: []string{"owned runtime result verified"}}, nil
	}
	catalog := s.navigation()
	runner, err := agent.New(agent.Config{Workers: 1, Queue: 1}, s.project)
	if err != nil {
		cancel()
		return nil, err
	}
	requestQuery := queryRef
	if workspace {
		requestQuery = agent.Reference{}
	}
	run, err := runner.Submit(ctx, agent.Request{Workspace: workspace, Project: s.project, Agent: agentRef, Query: requestQuery, Briefs: briefs, Inputs: inputs, Task: task, Verify: verify})
	if err != nil {
		cancel()
		runner.Shutdown()
		return nil, err
	}
	s.run = run
	s.recording = recorder
	s.sourceRollback = rollback
	s.modelRun = modelRun
	s.borrowedCatalog = catalog
	s.runner = runner
	s.runCancel = cancel
	s.state.Borrowed = true
	go s.finishSource(run)
	return run, nil
}

// finishSource releases failed runs and completed scratch evaluations unless a panel needs handoff.
//
// Implements: J-08@3/AC-06, J-09@1/AC-03, J-20@1/AC-01, J-20@1/AC-17, J-20@5/AC-25.
func (s *Service) finishSource(run *agent.Run) {
	record, _ := run.Wait(context.Background())

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == run {
		s.publishRun()
		if record.State == agent.Succeeded && (!record.Workspace || s.preview != nil && s.preview.Class == "UIPanel") {
			return
		}
		_ = s.release()
	}
}

// sourceRevision copies an exact agent-run query into the interpreter's storage-independent input type.
//
// Implements: J-06@1/AC-03, J-06@1/AC-05.
func sourceRevision(revision project.Revision) smalltalk.Revision {
	return smalltalk.Revision{Kind: revision.Kind, Identifier: revision.Identifier, Version: revision.Version, Text: revision.Text}
}

// clearSourceObservation discards the previous source result and trace before
// executing a different run or closing the project.
//
// Implements: J-06@1/AC-05, J-06@1/AC-10, J-09@1/AC-04, J-11@3/AC-14, J-12@1/AC-05.
func (s *Service) clearSourceObservation() {
	s.observation.Lock()
	defer s.observation.Unlock()
	s.fileWrite = nil
	s.preview = nil
	s.result = nil
	s.trace = nil
	s.completions = nil
	s.briefEdits = nil
	s.learningInput = nil
	s.modelOutput.Reset()
	s.transcript.Reset()
	s.transcriptFull = false
}

// appendModelOutput captures bounded, valid text from a foreground model call.
//
// Implements: J-12@1/AC-09.
func (s *Service) appendModelOutput(delta string) {
	s.observation.Lock()
	defer s.observation.Unlock()
	if len(delta) <= smalltalk.MaxModelTextBytes-s.modelOutput.Len() && utf8.ValidString(delta) {
		s.modelOutput.WriteString(delta)
	}
}

// appendTranscript records text up to the per-run byte limit.
//
// Implements: J-10@7/AC-19.
func (s *Service) appendTranscript(text string) {
	const limit = 64 << 10
	s.observation.Lock()
	defer s.observation.Unlock()
	if s.transcriptFull {
		return
	}
	if len(text) > limit-s.transcript.Len() {
		s.transcript.WriteString("[Transcript limit reached]\n")
		s.transcriptFull = true
		return
	}
	s.transcript.WriteString(text)
}

// clearTranscript empties the current run output and resets its display limit.
//
// Implements: J-12@1/AC-11.
func (s *Service) clearTranscript() {
	s.observation.Lock()
	defer s.observation.Unlock()
	s.transcript.Reset()
	s.transcriptFull = false
}

// ExecutionPreview returns a copied bounded object preview without touching a borrowed runtime.
//
// Implements: J-06@1/AC-05, J-06@1/AC-10.
func (s *Service) ExecutionPreview() *object.PreviewNode {
	s.observation.Lock()
	defer s.observation.Unlock()
	return clonePreview(s.preview)
}

// ExecutionTrace returns a detached bounded trace for the current source run.
//
// Implements: J-06@1/AC-05, J-06@1/AC-10.
func (s *Service) ExecutionTrace() []string {
	s.observation.Lock()
	defer s.observation.Unlock()
	return append([]string(nil), s.trace...)
}

// clonePreview copies detached preview nodes so transport callers cannot mutate service state.
//
// Implements: J-06@1/AC-10.
func clonePreview(n *object.PreviewNode) *object.PreviewNode {
	if n == nil {
		return nil
	}
	c := *n
	c.Children = append([]object.PreviewEntry(nil), n.Children...)
	for i := range c.Children {
		c.Children[i].Key = clonePreview(c.Children[i].Key)
		c.Children[i].Value = clonePreview(c.Children[i].Value)
	}
	return &c
}

// AcceptResult stages a verified run's object and provenance under an explicit named root.
// It requires runner shutdown to have returned ownership and never implicitly saves.
//
// Implements: J-06@1/AC-07, J-09@1/AC-04, J-11@1/AC-03.
func (s *Service) AcceptResult(root string, replace bool, runID uint64) error {
	return s.acceptResult(root, "", false, replace, runID)
}

// AcceptExecution stages a result under a generated identifier with an optional display label.
//
// Implements: J-11@6/AC-19.
func (s *Service) AcceptExecution(label string, runID uint64) (string, error) {
	root := "result-" + rand.Text()
	if err := s.acceptResult(root, strings.TrimSpace(label), true, false, runID); err != nil {
		return "", err
	}
	return root, nil
}

// acceptResult stages a verified result under the requested storage key.
//
// Implements: J-10@1/AC-04, J-11@6/AC-18, J-11@6/AC-19, J-12@1/AC-05, J-13@1/AC-09, J-14@1/AC-07, J-16@4/AC-16, J-20@5/AC-25.
func (s *Service) acceptResult(root, label string, generated, replace bool, runID uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return err
	}
	if root == "" || strings.TrimSpace(root) != root || strings.ContainsAny(root, "/\\") || strings.HasPrefix(root, "__") {
		return errors.New("invalid or reserved result root name")
	}
	if s.run == nil || s.run.Snapshot().ID != runID || s.run.Snapshot().State != agent.Succeeded {
		return errors.New("the selected run is not a successful verified result")
	}
	record := s.run.Snapshot()
	if record.Workspace {
		return errors.New("a Workspace draft has no saved revision to accept")
	}
	if generated && label == "" {
		label = fmt.Sprintf("%s · Run %d · %s", record.Query.Identifier, record.ID, record.SubmittedAt.Format("Jan 2 15:04:05"))
	}

	s.observation.Lock()
	result := s.result
	trace := append([]string(nil), s.trace...)
	completions := slices.Clone(s.completions)
	s.observation.Unlock()
	if result == nil || !s.project.Runtime().Owns(result) {
		return errors.New("verified result is no longer available")
	}
	if _, ok := object.PanelView(result); ok {
		return errors.New("live interfaces cannot be saved as execution results")
	}
	if _, err := s.project.Runtime().Capture(map[string]*object.Object{root: result}); errors.Is(err, object.ErrFileCapability) {
		return fmt.Errorf("verified result cannot be saved: %w", err)
	}
	if _, exists := s.project.Root(root); exists && !replace {
		return errors.New("result root exists; explicit replacement confirmation is required")
	}
	provenance := s.project.Runtime().Dictionary()
	rt := s.project.Runtime()
	put := func(key string, value *object.Object) error {
		_, err := rt.Send(provenance, "at:put:", rt.String(key), value)
		return err
	}
	if err := put("schema", rt.String(acceptedResultSchema)); err != nil {
		return err
	}
	if err := put("project", rt.String(s.project.ID())); err != nil {
		return err
	}
	if err := put("result-id", rt.Integer(int64(result.ID()))); err != nil {
		return err
	}
	if err := put("run-id", rt.Integer(int64(runID))); err != nil {
		return err
	}
	for _, pair := range []struct {
		k string
		v agent.Reference
	}{{"agent", record.Agent}, {"query", record.Query}} {
		value := rt.String(fmt.Sprintf("%s@%d", pair.v.Identifier, pair.v.Version))
		if err := put(pair.k, value); err != nil {
			return err
		}
	}
	if label != "" {
		if err := put("label", rt.String(label)); err != nil {
			return err
		}
	}
	if len(record.Briefs) > 0 {
		refs, err := json.Marshal(record.Briefs)
		if err != nil {
			return err
		}
		if err := put("contexts", rt.String(string(refs))); err != nil {
			return err
		}
	}
	if record.Brief.Version > 0 {
		if err := put("context", rt.String(fmt.Sprintf("%s@%d", record.Brief.Identifier, record.Brief.Version))); err != nil {
			return err
		}
	}
	if s.modelRun || len(completions) != 0 {
		provider := "OpenAI"
		if len(completions) > 0 && completions[len(completions)-1].Provider != "" {
			provider = completions[len(completions)-1].Provider
		}
		if err := put("provider", rt.String(provider)); err != nil {
			return err
		}
		model := s.model
		if len(completions) != 0 {
			model = completions[len(completions)-1].Model
		}
		if err := put("model", rt.String(model)); err != nil {
			return err
		}
	}
	if len(completions) > 0 {
		data, err := json.Marshal(completions)
		if err != nil {
			return err
		}
		if err := put("completions", rt.String(string(data))); err != nil {
			return err
		}
	}
	traceValue := rt.OrderedCollection()
	for _, line := range trace {
		if _, err := rt.Send(traceValue, "add:", rt.String(line)); err != nil {
			return err
		}
	}
	if err := put("trace", traceValue); err != nil {
		return err
	}
	if err := put("verdict", rt.String("passed")); err != nil {
		return err
	}
	provenanceRoot := executionRootPrefix + root
	if _, exists := s.project.Root(provenanceRoot); exists && !replace {
		return errors.New("provenance root exists; explicit replacement confirmation is required")
	}
	if err := s.project.SetRoot(root, result); err != nil {
		return err
	}
	if err := s.project.SetRoot(provenanceRoot, provenance); err != nil {
		return err
	}
	s.state.Dirty = true
	return nil
}

// InspectRoot returns a bounded copied preview of a named project root when ownership is available.
//
// Implements: J-06@1/AC-10.
func (s *Service) InspectRoot(name string) (*object.PreviewNode, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	value, ok := s.project.Root(name)
	if !ok {
		return nil, errors.New("named result root does not exist")
	}
	return s.project.Runtime().Preview(value, 200, 8, 4096)
}

// release joins native work before restoring project ownership under the lock.
// It conservatively marks staged state because callbacks may have mutated it.
//
// Implements: J-05@1/AC-07, J-10@1/AC-05, J-12@1/AC-06, J-13@1/AC-05, J-13@1/AC-07, J-20@1/AC-01, J-20@1/AC-17.
func (s *Service) release() error {
	if s.runner == nil {
		return nil
	}
	s.runner.Shutdown()
	s.publishRun()
	if s.runCancel != nil {
		s.runCancel()
		s.runCancel = nil
	}
	s.runner = nil
	s.borrowedCatalog = Navigation{}
	s.state.Borrowed = false
	s.state.Dirty = true
	s.observation.Lock()
	edits, learning := s.briefEdits, s.learningInput
	s.briefEdits, s.learningInput = nil, nil
	s.observation.Unlock()
	rollback := s.sourceRollback
	s.sourceRollback = nil
	if rollback != nil && s.run.Snapshot().State != agent.Succeeded {
		rollback()
	}
	if s.run != nil {
		record := s.run.Snapshot()
		if record.State == agent.Succeeded {
			if err := s.applyBriefEdits(edits); err != nil {
				return err
			}
			s.applyLearned(s.pendingLearned)
			s.pendingLearned = nil
			s.startLearning(learning, record)
			return nil
		}
	}
	s.applyLearned(s.pendingLearned)
	s.pendingLearned = nil
	return nil
}

// Release cancels and joins the runner, including terminal runs still borrowing.
// It does not save or close the project; repeated release is harmless.
//
// Implements: J-05@1/AC-07, J-12@1/AC-06, J-17@1/AC-09.
func (s *Service) Release() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	if s.state.Closed {
		return ErrClosed
	}
	return s.release()
}

// Shutdown joins the runner and closes storage without implicitly saving.
// Concurrent callers serialize; uncooperative native callbacks can delay return.
//
// Implements: J-05@1/AC-01, J-05@1/AC-07, J-14@1/AC-07, J-16@4/AC-17, J-20@1/AC-03.
func (s *Service) Shutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Closed {
		return nil
	}
	err := s.release()
	if s.learningCancel != nil {
		s.learningCancel()
	}
	if s.project != nil {
		err = errors.Join(err, s.project.Close())
		s.project = nil
		s.history.Clear()
		s.diagnosticEnv = nil
		s.directDetails = false
		s.clearPanel()
	}
	s.savedExecutions = nil
	s.state = State{Closed: true}
	return err
}

// RunSnapshot returns copied execution metadata without reading a borrowed project.
//
// Implements: J-05@1/AC-07.
func (s *Service) RunSnapshot() *agent.Record {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.run == nil {
		return nil
	}
	record := s.run.Snapshot()
	return &record
}

// Cancel explicitly signals the latest run without returning project ownership.
//
// Implements: J-05@1/AC-07, J-17@1/AC-09.
func (s *Service) Cancel() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	if s.state.Closed {
		return ErrClosed
	}
	if s.run != nil {
		s.run.Cancel(context.Canceled)
	}
	return nil
}
