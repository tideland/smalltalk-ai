package webui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tideland/smalltalk-ai/internal/agent"
	"github.com/tideland/smalltalk-ai/internal/object"
)

// Startup selects a project and optional initial copy and run.
//
// Implements: J-17@1/AC-11, J-17@1/AC-13, J-20@1/AC-16.
type Startup struct {
	Project, Copy, Entry string
	Direct, Diagnostics  bool
}

// finishDirect signals graceful HTTP shutdown after a verified exit.
//
// Implements: J-17@1/AC-11.
func (s *Server) finishDirect(v object.UIView) {
	if s.direct && v.ID == 0 {
		s.once.Do(func() { close(s.done) })
	}
}

// startup selects only the named project and its latest matching entry.
//
// Implements: J-17@1/AC-08, J-17@1/AC-11, J-17@1/AC-13, INC-0002/AC-01, J-20@1/AC-16.
func (s *Server) startup(ctx context.Context, start Startup) error {
	if start.Project == "" {
		if start.Direct || start.Copy != "" {
			return errors.New("--project is required")
		}
		return nil
	}
	name := strings.TrimSuffix(start.Project, ".db")
	if strings.TrimSpace(name) == "" {
		return errors.New("expected a project name before .db")
	}
	path, err := s.path(name + ".db")
	if err != nil {
		return err
	}
	svc := s.Service
	if start.Copy != "" {
		if err := svc.CopySavedProject(start.Copy, path); err != nil {
			return err
		}
	}
	if err := svc.Open(path, false); err != nil {
		return err
	}
	if !start.Direct {
		return nil
	}
	if start.Entry == "" {
		start.Entry = "DemoApplication"
	}
	classes, err := svc.Classes()
	if err != nil {
		return err
	}
	var ref agent.Reference
	for _, c := range classes {
		if !c.Builtin && c.Class == start.Entry {
			ref = agent.Reference{Identifier: c.Identifier, Version: c.Version}
			break
		}
	}
	if ref.Identifier == "" {
		return fmt.Errorf("unknown entry class %q", start.Entry)
	}
	s.details = start.Diagnostics
	svc.SetDiagnosticAccess(s.token, s.details)
	svc.SetDirect()
	run, err := svc.StartEntry(ref)
	if err != nil {
		return err
	}
	record, err := run.Wait(ctx)
	if err != nil {
		return err
	}
	if record.State != agent.Succeeded {
		return fmt.Errorf("entry %s", record.State)
	}
	s.direct = true
	if v := svc.ExecutionPreview(); v != nil && v.Class == "UIPanel" {
		_, err = svc.OpenRunUI(record.ID)
		return err
	}
	if err := svc.Release(); err != nil {
		return err
	}
	if err := svc.Save(); err != nil {
		s.logAction("batch save failed", err.Error())
		// Keep the verified result available for retry without rerunning the entry.
		s.batchRetry = true
		_, openErr := svc.LaunchUI(ctx, batchRetry, agent.Reference{})
		if openErr != nil {
			return errors.Join(err, openErr)
		}
		return nil
	}
	s.finishDirect(object.UIView{})
	return nil
}

// batchRetry retains exclusive ownership until a direct batch can be saved.
const batchRetry = `| panel retry |
panel := UIPanel new application.
panel text: 'Save failed. Correct the storage problem and retry. The batch has finished.'.
panel columns: 1 rows: 1.
retry := UIButton new.
retry text: 'Retry save and exit'.
retry onAction: [panel close].
panel add: retry column: 1 row: 1 width: 1 height: 1.
panel`
