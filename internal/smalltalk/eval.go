package smalltalk

import (
	"context"
	"errors"
	"fmt"

	"github.com/tideland/smalltalk-ai/internal/object"
)

// Execute evaluates a workspace in the supplied runtime with explicit node, step, and depth budgets.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06.
func Execute(ctx context.Context, rt *object.Runtime, source string, revision string) (*object.Object, error) {
	result, _, err := ExecuteDetailed(ctx, rt, source, revision)
	return result, err
}

// ExecuteDetailed evaluates a workspace and returns a bounded source-call trace.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06, J-06@1/AC-10, J-07@1/AC-02.
func ExecuteDetailed(ctx context.Context, rt *object.Runtime, source string, revision string) (*object.Object, []string, error) {
	return ExecuteWithModel(ctx, rt, source, revision, nil)
}

// ExecuteWithModel evaluates the workspace with a completion capability shared
// by its source methods and blocks for the duration of this execution.
//
// Implements: J-09@1/AC-01, J-09@1/AC-02.
func ExecuteWithModel(ctx context.Context, rt *object.Runtime, source string, revision string, complete TextCompletion) (*object.Object, []string, error) {
	return ExecuteWithOutput(ctx, rt, source, revision, complete, nil)
}

// ExecuteWithOutput evaluates a workspace with optional model and line output capabilities.
//
// Implements: J-10@7/AC-19.
func ExecuteWithOutput(ctx context.Context, rt *object.Runtime, source, revision string, complete TextCompletion, output func(string)) (*object.Object, []string, error) {
	return ExecuteWithInputs(ctx, rt, source, revision, complete, output, "", false, nil)
}

// ExecuteWithInputs evaluates source with an optional immutable Brief and document input.
//
// Implements: J-11@1/AC-03, J-11@1/AC-04, J-11@1/AC-09.
func ExecuteWithInputs(ctx context.Context, rt *object.Runtime, source, revision string, complete TextCompletion, output func(string), contextText string, hasBrief bool, document *object.Object) (*object.Object, []string, error) {
	return ExecuteWithFiles(ctx, rt, source, revision, complete, output, contextText, hasBrief, document, TextFiles{})
}

// ExecuteWithFiles evaluates source with the explicitly configured host file operations.
//
// Implements: J-11@3/AC-13, J-11@3/AC-14.
func ExecuteWithFiles(ctx context.Context, rt *object.Runtime, source, revision string, complete TextCompletion, output func(string), contextText string, hasBrief bool, document *object.Object, files TextFiles) (*object.Object, []string, error) {
	var briefs []BriefInput
	if hasBrief {
		briefs = []BriefInput{{Text: contextText}}
	}
	return ExecuteWithBriefInputs(ctx, rt, source, revision, complete, output, briefs, document, files)
}

// ExecuteWithBriefInputs evaluates source with ordered Brief revisions and a document.
//
// Implements: J-11@6/AC-18, J-11@6/AC-20.
func ExecuteWithBriefInputs(ctx context.Context, rt *object.Runtime, source, revision string, complete TextCompletion, output func(string), briefs []BriefInput, document *object.Object, files TextFiles) (*object.Object, []string, error) {
	return ExecuteWithPromptBriefs(ctx, rt, source, revision, complete, TranscriptOutput{Append: output}, briefs, document, files, PromptBriefAccess{})
}

// ExecuteWithPromptBriefs evaluates source with a resolver for per-completion Brief references.
//
// Implements: J-12@1/AC-05, J-12@1/AC-06, J-13@1/AC-05, J-13@1/AC-08, J-13@1/AC-09.
func ExecuteWithPromptBriefs(ctx context.Context, rt *object.Runtime, source, revision string, complete TextCompletion, output TranscriptOutput, briefs []BriefInput, document *object.Object, files TextFiles, briefAccess PromptBriefAccess) (*object.Object, []string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(source) > MaxSource {
		return nil, nil, &Diagnostic{Document: "workspace", Revision: revision, Line: 1, Column: 1, Message: "source byte limit exceeded"}
	}
	ast, err := parseWorkspace(source, "workspace", revision)
	if err != nil {
		return nil, nil, err
	}
	budget := &executionBudget{steps: MaxSteps, trace: []string{"workspace"}, complete: complete, output: output, files: files, briefAccess: briefAccess}
	budget.briefs = append([]BriefInput(nil), briefs...)
	budget.document = document
	defer func() {
		budget.complete, budget.briefs, budget.document = nil, nil, nil
		budget.output = TranscriptOutput{}
		budget.files = TextFiles{}
		budget.paths, budget.streams = nil, nil
		budget.briefAccess = PromptBriefAccess{}
	}()
	ctx = context.WithValue(ctx, budgetKey{}, budget)
	f := frame{source: source, document: "workspace", revision: revision, rt: rt, ctx: ctx, locals: map[string]*object.Object{}, args: map[string]*object.Object{}, budget: budget}
	for _, temp := range ast.temps {
		f.locals[temp] = rt.Nil()
	}
	result, err := f.run(ast.body, false)
	return result, append([]string(nil), budget.trace...), err
}

// frame evaluates source in one lexical activation over the existing object runtime.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06, J-07@1/AC-02.
type frame struct {
	source, document, revision string
	rt                         *object.Runtime
	activation                 *object.Activation
	ctx                        context.Context
	locals, args               map[string]*object.Object
	slots                      map[string]bool
	parent                     *frame
	budget                     *executionBudget
}

// budgetKey identifies the per-execution budget attached to context propagation.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06.
type budgetKey struct{}

// executionBudget shares step, depth, bounded trace, and model allowance across source calls.
//
// Implements: J-06@1/AC-05, J-06@1/AC-06, J-06@1/AC-10, J-09@1/AC-01, J-11@1/AC-03, J-11@1/AC-04, J-11@3/AC-13, J-11@6/AC-18, J-13@1/AC-08, J-13@1/AC-09, J-14@1/AC-07, J-15@1/AC-05.
type executionBudget struct {
	uiEvent      bool
	paths        map[*object.Object]string
	streams      map[*object.Object]*fileStream
	files        TextFiles
	mcp          map[*object.Object]MCPCall
	briefs       []BriefInput
	document     *object.Object
	complete     TextCompletion
	output       TranscriptOutput
	modelCalls   int
	briefAccess  PromptBriefAccess
	steps, depth int
	trace        []string
	stack        []string
}

// run evaluates statements and returns self for implicit method returns.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06, J-07@1/AC-02.
func (f *frame) run(stmts []statement, method bool) (*object.Object, error) {
	last := f.rt.Nil()
	for _, s := range stmts {
		v, err := f.eval(s.value, 0)
		if err != nil {
			return nil, err
		}
		if s.hasAssign {
			if err := f.assign(s.name, v); err != nil {
				return nil, f.locate(s.assignPos, err)
			}
		}
		if s.ret {
			return v, nil
		}
		last = v
	}
	if method {
		return f.activation.Self(), nil
	}
	return last, nil
}

// lexical finds the nearest frame that declares a name, including nil-valued temporaries.
//
// Implements: J-07@1/AC-02.
func (f *frame) lexical(name string) *frame {
	for scope := f; scope != nil; scope = scope.parent {
		if scope.locals[name] != nil || scope.args[name] != nil {
			return scope
		}
	}
	return nil
}

// assign updates a captured temporary or defining-class slot and rejects argument writes.
//
// Implements: J-06@1/AC-02, J-07@1/AC-02.
func (f *frame) assign(name string, value *object.Object) error {
	if scope := f.lexical(name); scope != nil {
		if scope.args[name] == nil {
			scope.locals[name] = value
			return nil
		}
	} else if f.activation != nil && f.slots[name] {
		return f.activation.SetSlot(name, value)
	}
	return fmt.Errorf("cannot assign to %s", name)
}

// locate adds source coordinates and the current call stack to an unlocated error.
//
// Implements: J-06@1/AC-01, J-07@1/AC-05.
func (f *frame) locate(pos int, failure error) error {
	var located *Diagnostic
	if failure == nil || errors.As(failure, &located) {
		return failure
	}
	located = diagnostic(f.source, f.document, f.revision, pos, failure.Error())
	located.cause = failure
	located.Stack = append([]string(nil), f.budget.stack...)
	return located
}

// closure captures the defining frame while each call allocates fresh locals.
//
// Implements: J-07@1/AC-02, J-07@1/AC-05, J-14@1/AC-07.
func (f *frame) closure(e expr) (*object.Object, error) {
	return f.rt.NewBlock(len(e.block.args), func(ctx context.Context, args []*object.Object) (*object.Object, error) {
		budget, _ := ctx.Value(budgetKey{}).(*executionBudget)
		if budget == nil || (budget != f.budget && !budget.uiEvent) {
			return nil, errors.New("block can only be invoked within its defining source execution")
		}
		if budget.depth >= MaxDepth {
			return nil, f.locate(e.pos, errors.New("source call depth exceeded"))
		}
		budget.steps--
		if budget.steps < 0 {
			return nil, f.locate(e.pos, errors.New("source evaluation step budget exhausted"))
		}
		budget.depth++
		budget.stack = append(budget.stack, f.document+" block "+f.revision)
		defer func() {
			budget.depth--
			budget.stack = budget.stack[:len(budget.stack)-1]
		}()
		child := frame{
			source: f.source, document: f.document, revision: f.revision,
			rt: f.rt, activation: f.activation, slots: f.slots,
			ctx: ctx, budget: budget, parent: f,
			locals: map[string]*object.Object{}, args: map[string]*object.Object{},
		}
		for i, name := range e.block.args {
			child.args[name] = args[i]
		}
		for _, name := range e.block.temps {
			child.locals[name] = f.rt.Nil()
		}
		return child.run(e.block.body, false)
	})
}

// eval evaluates an AST node and checks cancellation, depth, and step bounds first.
//
// Implements: J-06@1/AC-01, J-06@1/AC-02, J-06@1/AC-06, J-07@1/AC-05, J-08@1/AC-02, J-09@1/AC-01, J-10@7/AC-19, J-10@8/AC-21, J-10@8/AC-22, J-11@1/AC-04, J-11@3/AC-13, J-11@4/AC-16, J-11@6/AC-20, J-13@1/AC-05, J-13@1/AC-07, J-13@1/AC-08, J-13@1/AC-09, J-14@1/AC-01, J-15@1/AC-05.
func (f *frame) eval(e expr, depth int) (result *object.Object, failure error) {
	defer func() { failure = f.locate(e.pos, failure) }()
	if err := f.ctx.Err(); err != nil {
		return nil, err
	}
	if depth+f.budget.depth >= MaxDepth {
		return nil, errors.New("source call depth exceeded")
	}
	f.budget.steps--
	if f.budget.steps < 0 {
		return nil, errors.New("source evaluation step budget exhausted")
	}
	switch e.kind {
	case "block":
		return f.closure(e)
	case "string":
		return f.rt.String(e.text), nil
	case "int":
		return f.rt.ParseInteger(e.text)
	case "symbol":
		return f.rt.Symbol(e.text), nil
	case "literal":
		switch e.text {
		case "true":
			return f.rt.Boolean(true), nil
		case "false":
			return f.rt.Boolean(false), nil
		case "self":
			if f.activation == nil {
				return nil, errors.New("self is unavailable in a workspace")
			}
			return f.activation.Self(), nil
		default:
			return f.rt.Nil(), nil
		}
	case "name":
		if e.text == "self" && f.activation != nil {
			return f.activation.Self(), nil
		}
		if scope := f.lexical(e.text); scope != nil {
			if value := scope.locals[e.text]; value != nil {
				return value, nil
			}
			return scope.args[e.text], nil
		}
		if f.activation != nil && f.slots[e.text] {
			return f.activation.Slot(e.text)
		}
		if _, exists := f.rt.Class(e.text); exists {
			return nil, fmt.Errorf("class receiver is only valid for %s new", e.text)
		}
		if value, ok := f.namedRoot(e.text); ok {
			return value, nil
		}
		return nil, fmt.Errorf("unknown variable %s", e.text)
	case "send":
		if class, ok := f.className(e.args[0]); ok {
			if value, handled, err := f.definitionMessage(class, e, depth); handled {
				return value, err
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "FileSystem" && e.text == "workingDirectory" {
			if class, _ := f.rt.Class(name); class.IsDataSourceService() {
				if f.budget.files.Info == nil {
					return nil, errors.New("project has no FileSystem data directory")
				}
				return f.fileReference("."), nil
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "FileSystem" && (e.text == "readText:" || e.text == "writeText:contents:") {
			if class, _ := f.rt.Class(name); class.IsDataSourceService() {
				return f.fileMessage(e, depth)
			}
		}
		if name, ok := f.className(e.args[0]); ok {
			if _, shadowed := f.rt.Class(name); !shadowed {
				switch {
				case name == "MCP" && e.text == "connectionNamed:":
					return f.mcpConnection(e.args[1], depth)
				case (name == "Briefs" || name == "Contexts") && (e.text == "add:contents:" || e.text == "update:content:"):
					return f.editBrief(e, depth)
				case name == "Prompt" && e.text == "documentJSON":
					if f.budget.document != nil {
						return f.budget.document, nil
					}
					return f.rt.Nil(), nil
				}
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "Model" && e.text == "complete:" {
			if _, exists := f.rt.Class(name); !exists {
				return f.complete(e.args[1], depth, object.ModelHandle{})
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "Models" && e.text == "choose:model:" {
			if _, exists := f.rt.Class(name); !exists {
				return f.chooseModel(e, depth)
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "Prompt" && e.text == "new:" {
			if _, exists := f.rt.Class(name); !exists {
				text, err := f.eval(e.args[1], depth)
				if err != nil {
					return nil, err
				}
				return f.rt.NewPrompt(text, MaxPromptBytes)
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "JSON" && e.text == "decode:" {
			if _, exists := f.rt.Class(name); !exists {
				return f.decodeJSON(e.args[1], depth)
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "JSON" && e.text == "encode:" {
			if _, exists := f.rt.Class(name); !exists {
				value, err := f.eval(e.args[1], depth)
				if err != nil {
					return nil, err
				}
				return f.rt.EncodeJSON(value)
			}
		}
		if name, ok := f.className(e.args[0]); ok && name == "Transcript" {
			if _, exists := f.rt.Class(name); !exists {
				if value, handled, err := f.transcriptMessage(e, depth); handled {
					return value, err
				}
			}
		}

		if name, ok := f.className(e.args[0]); ok && name == "Decimal" && (e.text == "fromString:" || e.text == "fromInteger:") {
			value, err := f.eval(e.args[1], depth)
			if err != nil {
				return nil, err
			}
			if e.text == "fromInteger:" {
				return f.rt.DecimalFromInteger(value)
			}
			text, ok := value.Text()
			if !ok || value.Class().Name() != "String" {
				return nil, errors.New("Decimal fromString: requires a String")
			}
			return f.rt.DecimalFromString(text)
		}
		if e.text == "new:" && len(e.args) == 2 {
			if name, ok := f.className(e.args[0]); ok && name == "Array" {
				size, err := f.eval(e.args[1], depth)
				if err != nil {
					return nil, err
				}
				n, ok := size.Integer()
				if !ok {
					return nil, errors.New("Array size must be an Integer")
				}
				return f.rt.Array(n)
			}
		}
		if e.text == "new" && len(e.args) == 1 {
			if name, ok := f.className(e.args[0]); ok {
				switch name {
				case "Array":
					return f.rt.Array(0)
				case "Dictionary":
					return f.rt.Dictionary(), nil
				case "Set":
					return f.rt.Set(), nil
				case "OrderedCollection":
					return f.rt.OrderedCollection(), nil
				default:
					c, exists := f.rt.Class(name)
					if !exists {
						return nil, fmt.Errorf("unknown class %s", name)
					}
					return f.rt.New(c)
				}
			}
		}
		recv, err := f.eval(e.args[0], depth)
		if err != nil {
			return nil, err
		}
		if handle, ok := recv.ModelHandle(); ok && e.text == "complete:" {
			return f.complete(e.args[1], depth, handle)
		}
		args := make([]*object.Object, len(e.args)-1)
		for i := 1; i < len(e.args); i++ {
			args[i-1], err = f.eval(e.args[i], depth)
			if err != nil {
				return nil, err
			}
		}
		if call, ok := f.budget.mcp[recv]; ok && e.text == "callTool:arguments:" {
			return f.callMCP(call, args)
		}
		if path, ok := f.budget.paths[recv]; ok {
			return f.pathMessage(path, e.text, args)
		}
		if stream, ok := f.budget.streams[recv]; ok {
			return f.streamMessage(recv, stream, e.text, args)
		}
		if e.text == "assignRoot:" && f.budget.briefAccess.Project.Assign != nil {
			key, ok := args[0].Text()
			if !ok || args[0].Class().Name() != "Symbol" || !identifier(key) {
				return nil, errors.New("assignRoot: requires a Symbol identifier")
			}
			return recv, f.budget.briefAccess.Project.Assign(key, recv)
		}
		return f.rt.SendContext(f.ctx, recv, e.text, args...)
	}
	return nil, errors.New("invalid AST node")
}

// className recognizes the syntactic class receiver form permitted by the subset.
//
// Implements: J-06@1/AC-01, J-07@1/AC-02.
func (f *frame) className(e expr) (string, bool) {
	if e.kind == "name" && f.lexical(e.text) == nil && !f.slots[e.text] {
		if _, ok := f.namedRoot(e.text); ok {
			return "", false
		}
		return e.text, true
	}
	return "", false
}
