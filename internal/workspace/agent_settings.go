package workspace

import (
	"errors"
	"os"
	"runtime"
	"slices"

	"github.com/tideland/smalltalk-ai/internal/acp"
)

// activeAgents snapshots the ordered aliases for a run or panel.
//
// Implements: J-16@6/AC-26.
func (s *Service) activeAgents() []acp.Adapter {
	s.providers.mu.Lock()
	defer s.providers.mu.Unlock()
	return s.agentList(s.providers.settings)
}

// agentList combines startup definitions and local settings without mutating either.
//
// Implements: J-16@6/AC-26.
func (s *Service) agentList(settings hostSettings) []acp.Adapter {
	var list []acp.Adapter
	for _, a := range s.adapters {
		if !slices.Contains(settings.Disabled, a.Name) {
			list = append(list, a)
		}
	}
	list = append(list, settings.Agents...)
	for i, a := range list {
		if a.Name == settings.Preferred {
			copy(list[1:i+1], list[:i])
			list[0] = a
			break
		}
	}
	return list
}

// CheckAgent validates an adapter without registering it or starting a process.
//
// Implements: J-16@11/AC-41.
func (s *Service) CheckAgent(a acp.Adapter) error {
	s.providers.mu.Lock()
	defer s.providers.mu.Unlock()
	return s.checkAgentLocked(a)
}

// checkAgentLocked checks both the active alias list and the host file.
//
// Implements: J-16@11/AC-40, J-16@11/AC-41.
func (s *Service) checkAgentLocked(a acp.Adapter) error {
	if s.adapterError != nil {
		return s.adapterError
	}
	if err := acp.Validate(append(s.agentList(s.providers.settings), a)); err != nil {
		return err
	}
	file, err := os.Stat(a.Command)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return errors.New("Executable not found on the STAI host. Check the path and enter any arguments separately in step 2.")
	case err != nil:
		return errors.New("Cannot inspect the executable on the STAI host. Check the path and access permissions.")
	case !file.Mode().IsRegular():
		return errors.New("Executable path must point to a regular file. Select the adapter executable itself.")
	case runtime.GOOS != "windows" && file.Mode().Perm()&0111 == 0:
		return errors.New("The selected file has no execute permission. Check the adapter installation.")
	}
	return nil
}

// AddAgent registers a trusted, installed adapter without starting it.
//
// Implements: J-16@6/AC-26, J-16@11/AC-41, J-17@1/AC-09, INC-0002/AC-03.
func (s *Service) AddAgent(a acp.Adapter) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	return s.addAgentLocked(a)
}

// addAgentLocked registers a validated adapter without launching it.
//
// Implements: INC-0002/AC-03.
func (s *Service) addAgentLocked(a acp.Adapter) error {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := s.checkAgentLocked(a); err != nil {
		return err
	}
	prefs := r.settings
	a.Args = slices.Clone(a.Args)
	a.Env = slices.Clone(a.Env)
	prefs.Agents = append(slices.Clone(prefs.Agents), a)
	return r.store(prefs)
}

// ChooseAgent sets the preferred adapter or removes it from future selections.
// Startup adapters are disabled locally without changing the environment.
//
// Implements: J-16@6/AC-26, J-17@1/AC-09, INC-0002/AC-03.
func (s *Service) ChooseAgent(name string, remove bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Application {
		return ErrBusy
	}
	return s.chooseAgentLocked(name, remove)
}

// chooseAgentLocked updates host agent preferences for subsequent sessions.
//
// Implements: INC-0002/AC-03.
func (s *Service) chooseAgentLocked(name string, remove bool) error {
	r := &s.providers
	r.mu.Lock()
	defer r.mu.Unlock()
	prefs := r.settings
	matches := func(a acp.Adapter) bool { return a.Name == name }
	if !slices.ContainsFunc(s.agentList(prefs), matches) {
		return errors.New("select an active agent")
	}
	if !remove {
		prefs.Preferred = name
		return r.store(prefs)
	}
	if i := slices.IndexFunc(prefs.Agents, matches); i >= 0 {
		prefs.Agents = slices.Delete(slices.Clone(prefs.Agents), i, i+1)
	} else {
		prefs.Disabled = append(slices.Clone(prefs.Disabled), name)
	}
	if prefs.Preferred == name {
		prefs.Preferred = ""
	}
	return r.store(prefs)
}
