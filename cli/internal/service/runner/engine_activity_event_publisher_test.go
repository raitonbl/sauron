package runner

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// activitySteps binds a step that passes and, when reports is set, reports after each step the
// activity of a scenario that works on a branch named after it, as the integration root does.
func activitySteps(reports bool) service.ScenarioInitializer {
	return func(_ service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
		var scenario *godog.Scenario
		sc.Before(func(ctx context.Context, p *godog.Scenario) (context.Context, error) {
			scenario = p
			return ctx, nil
		})
		sc.Step(`^passes$`, func() error { return nil })
		sc.StepContext().After(func(ctx context.Context, _ *godog.Step, _ godog.StepResultStatus, _ error) (context.Context, error) {
			if reports {
				report(scenario, activityOn(scenario.Name))
			}
			return ctx, nil
		})
	}
}

func activityOn(branch string) service.EngineActivity {
	return service.EngineActivity{
		Branch:    branch,
		Workflows: []service.WorkflowRun{{ID: "run-" + branch, URL: "https://ci.local/runs/run-" + branch}},
	}
}

func activityChangedIn(events []service.Event) []service.ScenarioEngineActivityChangedEvent {
	var changed []service.ScenarioEngineActivityChangedEvent
	for _, e := range events {
		if c, ok := e.(service.ScenarioEngineActivityChangedEvent); ok {
			changed = append(changed, c)
		}
	}
	return changed
}

// TestEngineActivityEventPublisher runs scenarios in a bubble, on the real suite runner, with an
// initializer whose step hook reports activity, and pins the ScenarioEngineActivityChangedEvent the
// monitor receives: when, for which planned scenario, with which activity.
func TestEngineActivityEventPublisher(t *testing.T) {
	tests := []struct {
		name         string
		feature      string
		concurrency  int
		reports      bool
		wantEvents   []string
		wantActivity []string
	}{
		{
			name:    "sent between the step's start and its end, for its scenario",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			reports: true,
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s activity s on s",
				"0s step 0 PASSED",
				"0s finished s PASSED",
			},
			wantActivity: []string{"s"},
		},
		{
			name:         "two scenarios at once: each event names its own",
			feature:      "Feature: f\n  Scenario: one\n    Given passes\n  Scenario: two\n    Given passes\n",
			concurrency:  2,
			reports:      true,
			wantActivity: []string{"one", "two"},
		},
		{
			name:    "an initializer that never reports: no such event",
			feature: "Feature: f\n  Scenario: s\n    Given passes\n",
			wantEvents: []string{
				"0s started s",
				"0s step 0 started",
				"0s step 0 PASSED",
				"0s finished s PASSED",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				feature := newFeature(t, "f.feature", tt.feature)
				publish, events := recordEvents()
				s := suiteOn(t, publish, feature)
				s.Concurrency = max(tt.concurrency, 1)
				planned := map[string]string{}
				for _, p := range feature.Pickles {
					planned[p.Name] = service.Scenario{Source: feature.Source, Pickle: p}.Location()
				}

				// Act
				err := newGodogSuiteRunner(zap.NewNop(), noopTracer, activitySteps(tt.reports)).Run(t.Context(), s)

				// Assert
				require.NoError(t, err)
				got := events()
				if tt.wantEvents != nil {
					assert.Equal(t, tt.wantEvents, describeAll(start, got))
				}
				var reported []string
				for _, changed := range activityChangedIn(got) {
					reported = append(reported, changed.Scenario.Name)
					assert.Equal(t, planned[changed.Scenario.Name], changed.Scenario.Location(), "found in the plan by its location")
					assert.Equal(t, feature.Source, changed.Scenario.Source)
					assert.Equal(t, activityOn(changed.Scenario.Name), changed.Activity)
				}
				assert.ElementsMatch(t, tt.wantActivity, reported)
			})
		})
	}
}
