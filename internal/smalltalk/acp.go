package smalltalk

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/acp"
	"github.com/tideland/smalltalk-ai/internal/diagnostics"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// AgentScope owns the live processes of one entry run or interactive panel.
//
// Implements: J-16@4/AC-16, J-16@4/AC-17.
type AgentScope struct {
	Adapters    []acp.Adapter
	ConfigError error
	Output      func(string)
	sessions    map[*object.Object]*acp.Session
}

// Close releases every session even when Smalltalk exits without sending close.
//
// Implements: J-16@4/AC-17.
func (a *AgentScope) Close() {
	if a == nil {
		return
	}
	for key, s := range a.sessions {
		s.Close()
		delete(a.sessions, key)
	}
}

// adapter resolves the default or an exact host-supplied name.
//
// Implements: J-16@4/AC-15.
func (a *AgentScope) adapter(name string) (acp.Adapter, error) {
	if a == nil {
		return acp.Adapter{}, errors.New("ACP is unavailable in this execution")
	}
	if a.ConfigError != nil {
		return acp.Adapter{}, a.ConfigError
	}
	if len(a.Adapters) == 0 {
		return acp.Adapter{}, errors.New("configure STAI_ACP_AGENTS before using Agent")
	}
	for _, v := range a.Adapters {
		if name == "" || v.Name == name {
			return v, nil
		}
	}
	return acp.Adapter{}, fmt.Errorf("unknown ACP agent %q", name)
}

// chooseAgent resolves a Symbol without starting a process.
//
// Implements: J-16@4/AC-16.
func (f *frame) chooseAgent(arg expr, depth int) (*object.Object, error) {
	value, err := f.eval(arg, depth)
	if err != nil {
		return nil, err
	}
	name, ok := value.Text()
	if !ok || name == "" || value.Class().Name() != "Symbol" {
		return nil, errors.New("Agents choose: requires a Symbol")
	}
	if _, err = f.budget.briefAccess.Agents.adapter(name); err != nil {
		return nil, err
	}
	return f.rt.NewAgentHandle(object.AgentHandle{Name: name}), nil
}

// agentMessage handles selection, multi-turn calls and idempotent close.
//
// Implements: J-16@4/AC-16, J-16@4/AC-17, J-16@10/AC-37, J-17@1/AC-20, J-20@1/AC-10, J-20@1/AC-12.
func (f *frame) agentMessage(recv *object.Object, h object.AgentHandle, e expr, depth int) (*object.Object, error) {
	var handler *object.Object
	if e.text == "complete:ifUnavailable:" && !h.Session {
		block, err := f.eval(e.args[2], depth)
		if err != nil {
			return nil, err
		}
		if err = f.rt.ValidateBlock(block, 1); err != nil {
			return nil, err
		}
		handler = block
		e.text = "complete:"
	}
	unavailable := func(err error) (*object.Object, error) {
		if handler == nil || f.ctx.Err() != nil {
			return nil, err
		}
		return f.rt.SendContext(f.ctx, handler, "value:", f.rt.String(err.Error()))
	}
	scope := f.budget.briefAccess.Agents
	a := acp.Adapter{Name: h.Name}
	var err error
	if !h.Session || scope == nil {
		a, err = scope.adapter(h.Name)
		if err != nil {
			return unavailable(err)
		}
	}
	if h.Session && e.text == "close" {
		if s := scope.sessions[recv]; s != nil {
			s.Close()
			delete(scope.sessions, recv)
		}
		return f.rt.Nil(), nil
	}
	if e.text != "complete:" && (h.Session || e.text != "newSession") {
		return nil, fmt.Errorf("unsupported ACP message %s", e.text)
	}
	var details map[string]any
	if diagnostics.Enabled(f.ctx) {
		details = map[string]any{"agent": a.Name, "operation": e.text}
	}
	var prompt string
	if e.text == "complete:" {
		if h.Session && scope.sessions[recv] == nil {
			return nil, errors.New("ACP session closed")
		}
		value, err := f.eval(e.args[1], depth)
		if err != nil {
			return nil, err
		}
		if f.budget.modelCalls >= maxModelCalls {
			return nil, errors.New("at most four completions per execution")
		}
		var refs []object.PromptBrief
		prompt, refs, err = f.composePrompt(value, details)
		if err != nil {
			return nil, err
		}
		f.budget.modelCalls++
		if record := f.budget.briefAccess.OnCompletion; record != nil {
			record(object.ModelHandle{Provider: "ACP", Connection: "acp:stdio", Model: a.Name}, refs)
		}
	}
	session := scope.sessions[recv]
	if h.Session && session == nil {
		return nil, errors.New("ACP session closed")
	}
	if !h.Session && len(scope.sessions) >= 4 {
		return nil, errors.New("at most four open ACP sessions")
	}
	if details != nil {
		details["submitted"] = prompt
	}
	finish := diagnostics.Start(f.ctx, "Agent", details)
	if !h.Session {
		session, err = acp.Open(f.ctx, a)
		if err != nil {
			finish(nil, err)
			return unavailable(err)
		}
		if e.text == "newSession" {
			handle := f.rt.NewAgentHandle(object.AgentHandle{Name: a.Name, Session: true})
			if scope.sessions == nil {
				scope.sessions = make(map[*object.Object]*acp.Session)
			}
			scope.sessions[handle] = session
			finish(nil, nil)
			return handle, nil
		}
		defer session.Close()
	}
	reply, err := session.Complete(f.ctx, prompt, MaxModelTextBytes, scope.Output)
	finish(map[string]any{"response": reply}, err)
	if err != nil {
		if h.Session {
			delete(scope.sessions, recv)
		}
		return unavailable(err)
	}
	if strings.TrimSpace(reply) == "" {
		return unavailable(errors.New("ACP returned empty text"))
	}
	return f.rt.String(reply), nil
}
