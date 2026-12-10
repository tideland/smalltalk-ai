package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tideland/smalltalk-ai/internal/object"
	"github.com/tideland/smalltalk-ai/internal/project"
	"github.com/tideland/smalltalk-ai/internal/smalltalk"
)

// TechnicalTest identifies a staged test and the revision that supplies its source.
type TechnicalTest struct {
	Class, Selector, Owner, Identifier string
	Version                            int
}

// TechnicalTestResult records the outcome and phase of an isolated test.
type TechnicalTestResult struct {
	TechnicalTest
	State, Phase, Message string
	Diagnostics           []smalltalk.Diagnostic
}

// TechnicalTests lists discoverable tests in the current staged project.
func (s *Service) TechnicalTests() ([]TechnicalTest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	return s.technicalTests()
}

// technicalTests discovers effective unary test methods on TestCase subclasses.
func (s *Service) technicalTests() ([]TechnicalTest, error) {
	classes, err := s.classes()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]ClassRevision, len(classes))
	for _, class := range classes {
		byName[class.Class] = class
	}
	tests := []TechnicalTest{}
	for _, class := range classes {
		seenClasses, seenMethods := map[string]bool{}, map[string]bool{}
		var candidates []TechnicalTest
		for current := class; current.Class != "" && !seenClasses[current.Class]; current = byName[current.Superclass] {
			seenClasses[current.Class] = true
			for _, method := range current.Methods {
				name := method.Selector
				if !strings.HasPrefix(name, "test") || name == "test" || strings.Contains(name, ":") || seenMethods[name] {
					continue
				}
				seenMethods[name] = true
				candidates = append(candidates, TechnicalTest{class.Class, name, current.Class, current.Identifier, current.Version})
			}
			if current.Superclass == "TestCase" {
				tests = append(tests, candidates...)
				break
			}
		}
	}
	return tests, nil
}

// RunTechnicalTests runs a selected method, class, or project suite synchronously.
func (s *Service) RunTechnicalTests(ctx context.Context, className, selector string) ([]TechnicalTestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.access(); err != nil {
		return nil, err
	}
	tests, err := s.technicalTests()
	if err != nil {
		return nil, err
	}
	classes, err := s.classes()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]ClassRevision, len(classes))
	for _, class := range classes {
		byName[class.Class] = class
	}
	results := []TechnicalTestResult{}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, test := range tests {
		if className != "" && test.Class != className || selector != "" && test.Selector != selector {
			continue
		}
		if err := ctx.Err(); err != nil {
			results = append(results, TechnicalTestResult{TechnicalTest: test, State: "skipped", Message: err.Error()})
			continue
		}
		results = append(results, s.runTechnicalTest(ctx, test, byName[test.Class]))
	}
	return results, nil
}

// runTechnicalTest executes one fixture and restores staged state on every outcome.
func (s *Service) runTechnicalTest(ctx context.Context, test TechnicalTest, class ClassRevision) TechnicalTestResult {
	restore := s.project.SourceRollback()
	defer restore()
	result := TechnicalTestResult{TechnicalTest: test, State: "passed"}
	record := func(phase string, err error) {
		if err == nil {
			return
		}
		if result.Message != "" {
			result.Message += "\n"
		}
		result.Message += phase + ": " + err.Error()
		if result.Phase == "" {
			result.Phase = phase
		}
		if result.State == "passed" && errors.Is(err, object.ErrAssertion) {
			result.State = "failed"
		} else if !errors.Is(err, object.ErrAssertion) {
			result.State = "error"
		}
		var diagnostic *smalltalk.Diagnostic
		if errors.As(err, &diagnostic) {
			result.Diagnostics = append(result.Diagnostics, *diagnostic)
		}
	}
	revision, ok := s.project.Revision("query", class.Identifier, class.Version)
	if !ok {
		record("load", fmt.Errorf("test class revision is unavailable"))
		return result
	}
	if _, _, err := activateSource(s.project, revision); err != nil {
		record("load", err)
		return result
	}
	rt := s.project.Runtime()
	resolved, _ := rt.Class(class.Class)
	fixture, err := rt.New(resolved)
	if err != nil {
		record("new", err)
		return result
	}
	access := s.uiAccess(newBriefEdits(s.project))
	invoke := func(selector string) error {
		phaseContext, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		return smalltalk.InvokeTestMethod(phaseContext, rt, fixture, selector, access)
	}
	err = invoke("setUp")
	record("setUp", err)
	if err == nil {
		record(test.Selector, invoke(test.Selector))
	}
	record("tearDown", invoke("tearDown"))
	return result
}

// StageNumericTests installs an example suite for integer promotion and decimal rounding.
func (s *Service) StageNumericTests() error {
	definition := smalltalk.Definition{
		Schema: smalltalk.Schema, Class: "ExactNumbersTest", Superclass: "TestCase",
		Workspace: "ExactNumbersTest new",
		Methods: []smalltalk.Method{
			{Protocol: "tests", Selector: "testIntegerPromotion", Source: "testIntegerPromotion\n    self assert: (9223372036854775807 + 1) asString equals: '9223372036854775808'"},
			{Protocol: "tests", Selector: "testFloorDivision", Source: "testFloorDivision\n    self assert: (-9223372036854775809 // 2) equals: -4611686018427387905"},
			{Protocol: "tests", Selector: "testDecimalRounding", Source: "testDecimalRounding\n    | amount |\n    amount := Decimal fromString: '2.5'.\n    self assert: (amount roundToScale: 0 rounding: #halfEven) asString equals: '2'"},
		},
	}
	text, err := smalltalk.Encode(definition)
	if err != nil {
		return err
	}
	return s.Stage(project.Revision{Kind: "query", Identifier: "exact-numbers-test", Version: 1, Text: text})
}
