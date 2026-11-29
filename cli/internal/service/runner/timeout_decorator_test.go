package runner

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// TestTimeoutDecorator checks what a decorator after timeoutDecorator sees in its After hook: whether the
// scenario's own timeout ran out, and a ctx cut from the cancellation.
func TestTimeoutDecorator(t *testing.T) {
	const feature = "Feature: f\n  Scenario: s\n    Given waits\n"
	tests := []struct {
		name    string
		timeout time.Duration
		wait    time.Duration
		parent  func(t *testing.T) context.Context
		want    bool
	}{
		{
			name:    "the scenario's own timeout ran out",
			timeout: time.Second,
			wait:    2 * time.Second,
			parent:  func(t *testing.T) context.Context { return t.Context() },
			want:    true,
		},
		{
			name:    "the scenario ended in time",
			timeout: time.Second,
			parent:  func(t *testing.T) context.Context { return t.Context() },
		},
		{
			name:   "no timeout",
			parent: func(t *testing.T) context.Context { return t.Context() },
		},
		{
			name:    "the run's deadline ran out, not the scenario's",
			timeout: time.Hour,
			wait:    2 * time.Second,
			parent: func(t *testing.T) context.Context {
				ctx, cancel := context.WithTimeout(t.Context(), time.Second)
				t.Cleanup(cancel)
				return ctx
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				in, err := newGodogSuiteInput(suiteOf(t, newFeature(t, "f.feature", feature)))
				require.NoError(t, err)
				initializer := func(_ service.FeatureDir, _ service.ActivityReporter, sc *godog.ScenarioContext) {
					sc.Step(`^waits$`, func() { time.Sleep(tt.wait) })
				}
				var timedOut []bool
				var errs []error
				recorder := scenarioDecoratorFunc(func(next scenarioHooks) scenarioHooks {
					return func(s *scenarioHookState, dir service.FeatureDir, report service.ActivityReporter, sc *godog.ScenarioContext) {
						next(s, dir, report, sc)
						sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
							timedOut = append(timedOut, s.timedOut)
							errs = append(errs, ctx.Err())
							return ctx, nil
						})
					}
				})

				// Act
				runChained(t, tt.parent(t), in, (&godogSuiteRunner{}).decorateInitializer(initializer, &timeoutDecorator{timeout: tt.timeout}, recorder))

				// Assert
				assert.Equal(t, []bool{tt.want}, timedOut)
				assert.Equal(t, []error{nil}, errs)
			})
		})
	}
}
