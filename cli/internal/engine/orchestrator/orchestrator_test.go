package orchestrator

import (
	"context"
	"io"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/config"
	"github.com/delfimarime/hecate/cli/internal/engine/executor"
	"github.com/delfimarime/hecate/cli/internal/engine/language"
)

const outline = `Feature: Deploy
  Scenario Outline: Deploy
    Given the project "group/x" on service "<service>"
    Then a workflow should be triggered

    Examples:
      | service         |
      | internal-gitlab |
      | github-org      |
`

// fakeExecutor records each execution and passes every scenario, writing its first
// step to its log.
type fakeExecutor struct {
	executions []executor.Execution
}

func (f *fakeExecutor) Execute(_ context.Context, execution executor.Execution) (*executor.Report, error) {
	f.executions = append(f.executions, execution)
	report := &executor.Report{}
	for _, feature := range execution.Features {
		for _, pickle := range feature.Pickles {
			scenario := language.Scenario{Source: feature.Source, Pickle: pickle}
			if execution.Logs != nil {
				log, err := execution.Logs.Open(scenario)
				if err != nil {
					return nil, err
				}
				_, _ = io.WriteString(log, pickle.Steps[0].Text)
				_ = log.Close()
			}
			report.Scenarios = append(report.Scenarios, executor.ScenarioResult{Scenario: scenario, Outcome: executor.OutcomePassed})
		}
	}
	return report, nil
}

func newFs(t *testing.T, files map[string]string) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	for path, content := range files {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	return fs
}

func TestOrchestratorRunsEachUnitAsOneExecution(t *testing.T) {
	fs := newFs(t, map[string]string{
		"books/smoke/a.feature":        outline,
		"books/smoke/team-a/b.feature": outline,
		"single/deploy.feature":        outline,
	})
	exec := &fakeExecutor{}
	cfg := config.Configuration{Execution: config.Execution{Concurrency: 4}}

	got, err := New(fs, NewDiscovery(fs), exec, cfg).Run(t.Context(), Plan{Paths: []string{"books/smoke", "single/deploy.feature"}, LogDir: "out"})

	require.NoError(t, err)
	assert.True(t, got.Passed())
	require.Len(t, exec.executions, 2, "one execution per unit")
	assert.Len(t, exec.executions[0].Features, 2, "a book's features run together")
	assert.Len(t, exec.executions[1].Features, 1)
	assert.Equal(t, 4, exec.executions[0].Concurrency)
	require.Len(t, got.Units, 2)
	assert.Equal(t, "smoke", got.Units[0].Unit.Book)
	assert.Len(t, got.Units[0].Scenarios, 4)
	logs := map[string]string{
		"out/smoke/a/Deploy.log":           `the project "group/x" on service "internal-gitlab"`,
		"out/smoke/a/Deploy[2].log":        `the project "group/x" on service "github-org"`,
		"out/smoke/team-a/b/Deploy.log":    `the project "group/x" on service "internal-gitlab"`,
		"out/deploy/Deploy.log":            `the project "group/x" on service "internal-gitlab"`,
		"out/deploy/Deploy[2].log":         `the project "group/x" on service "github-org"`,
		"out/smoke/team-a/b/Deploy[2].log": `the project "group/x" on service "github-org"`,
	}
	for path, want := range logs {
		content, err := afero.ReadFile(fs, path)
		require.NoError(t, err, path)
		assert.Equal(t, want, string(content), path)
	}
}

func TestOrchestratorFailsBeforeRunning(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		paths []string
	}{
		{name: "missing path", paths: []string{"absent"}},
		{
			name:  "a broken feature stops every unit",
			files: map[string]string{"ok.feature": outline, "broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"},
			paths: []string{"ok.feature", "broken.feature"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			exec := &fakeExecutor{}
			fs := newFs(t, tt.files)
			_, err := New(fs, NewDiscovery(fs), exec, config.Configuration{}).Run(t.Context(), Plan{Paths: tt.paths})
			require.Error(t, err)
			assert.Empty(t, exec.executions)
		})
	}
}

func TestUnitPassed(t *testing.T) {
	failed := UnitResult{Scenarios: []executor.ScenarioResult{{Outcome: executor.OutcomePassed}, {Outcome: executor.OutcomeErrored}}}
	assert.False(t, failed.Passed())
	assert.False(t, (&Result{Units: []UnitResult{{}, failed}}).Passed())
	assert.True(t, (&Result{Units: []UnitResult{{}}}).Passed())
}

func TestSlug(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "spaces", in: "Deploy waits for a manual trigger", want: "Deploy-waits-for-a-manual-trigger"},
		{name: "path separators and punctuation", in: "a/b: c?", want: "a-b-c"},
		{name: "keeps dots, dashes, underscores", in: "v1.2_rc-1", want: "v1.2_rc-1"},
		{name: "nothing usable", in: "///", want: "scenario"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, slug(tt.in))
		})
	}
}
