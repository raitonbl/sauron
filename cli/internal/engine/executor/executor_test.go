package executor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

func parse(t *testing.T, path, content string) language.Feature {
	t.Helper()
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	feature, err := language.Parse(fs, language.Source{Path: path, Rel: path})
	require.NoError(t, err)
	return feature
}

// memoryLogs keeps each scenario's log in memory, by scenario name.
type memoryLogs struct {
	mu   sync.Mutex
	logs map[string]*bytes.Buffer
}

func (m *memoryLogs) Open(s language.Scenario) (io.WriteCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b := &bytes.Buffer{}
	m.logs[s.Name] = b
	return nopCloser{b}, nil
}

func TestExecuteWithoutVocabulary(t *testing.T) {
	a := parse(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n  Scenario: two\n    Given b\n    Then c\n")
	b := parse(t, "b.feature", "Feature: b\n  Scenario: three\n    Given d\n")
	logs := &memoryLogs{logs: map[string]*bytes.Buffer{}}

	for _, concurrency := range []int{0, 3} {
		t.Run(fmt.Sprintf("concurrency %d", concurrency), func(t *testing.T) {
			report, err := New(zap.NewNop()).Execute(t.Context(), Execution{Features: []language.Feature{a, b}, Logs: logs, Concurrency: concurrency})

			require.NoError(t, err)
			require.Len(t, report.Scenarios, 3)
			var names []string
			for _, s := range report.Scenarios {
				names = append(names, s.Scenario.Name)
				assert.Equal(t, OutcomeErrored, s.Outcome)
				assert.ErrorIs(t, s.Err, ErrNotImplemented)
			}
			assert.Equal(t, []string{"one", "two", "three"}, names, "the order of the features, whatever finished first")
			assert.Equal(t, "a.feature", report.Scenarios[0].Scenario.Source.Path)
			assert.EqualError(t, report.Scenarios[1].Err, `executor: step not implemented: "b"`)
			assert.Equal(t, "step: b\n  undefined\nstep: c\n  undefined\n", logs.logs["two"].String())
		})
	}
}

func TestExecuteRunsHooks(t *testing.T) {
	feature := parse(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	var (
		mu     sync.Mutex
		events []string
	)
	record := func(event string) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, event)
	}
	hooks := Hooks{
		BeforeScenario: []BeforeScenarioHook{func(ctx context.Context, s language.Scenario) (context.Context, error) {
			record("before scenario " + s.Name)
			return ctx, nil
		}},
		BeforeStep: []BeforeStepHook{func(ctx context.Context, st *messages.PickleStep) (context.Context, error) {
			record("before step " + st.Text)
			return ctx, nil
		}},
		AfterStep: []AfterStepHook{func(ctx context.Context, st *messages.PickleStep, err error) (context.Context, error) {
			record("after step " + st.Text)
			return ctx, nil
		}},
		AfterScenario: []AfterScenarioHook{func(ctx context.Context, s language.Scenario, err error) (context.Context, error) {
			record(fmt.Sprintf("after scenario %s (failed: %t)", s.Name, err != nil))
			return ctx, nil
		}},
	}

	_, err := New(zap.NewNop()).Execute(t.Context(), Execution{Features: []language.Feature{feature}, Hooks: hooks})

	require.NoError(t, err)
	assert.Equal(t, []string{"before scenario one", "before step a", "after step a", "after scenario one (failed: true)"}, events)
}

func TestExecuteBeforeScenarioHookFailsTheScenario(t *testing.T) {
	feature := parse(t, "a.feature", "Feature: a\n  Scenario: one\n    Given a\n")
	errHook := errors.New("service unreachable")
	hooks := Hooks{BeforeScenario: []BeforeScenarioHook{func(ctx context.Context, _ language.Scenario) (context.Context, error) {
		return ctx, errHook
	}}}

	report, err := New(zap.NewNop()).Execute(t.Context(), Execution{Features: []language.Feature{feature}, Hooks: hooks})

	require.NoError(t, err)
	require.Len(t, report.Scenarios, 1)
	assert.Equal(t, OutcomeFailed, report.Scenarios[0].Outcome)
	assert.ErrorIs(t, report.Scenarios[0].Err, errHook)
}

func TestExecuteNothing(t *testing.T) {
	report, err := New(zap.NewNop()).Execute(t.Context(), Execution{})
	require.NoError(t, err)
	assert.Empty(t, report.Scenarios)
}

func TestOutcomeString(t *testing.T) {
	assert.Equal(t, "passed", OutcomePassed.String())
	assert.Equal(t, "failed", OutcomeFailed.String())
	assert.Equal(t, "errored", OutcomeErrored.String())
	assert.Equal(t, "unknown", Outcome(0).String())
}
