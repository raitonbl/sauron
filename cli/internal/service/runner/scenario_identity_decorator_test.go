package runner

import (
	"context"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestScenarioIdentityDecorator(t *testing.T) {
	// Arrange
	feature := newFeature(t, "release.feature", "Feature: Release\n  Scenario: Deploy\n    Given a step\n")
	feature.Source.Collection = "smoke"
	in, err := newGodogSuiteInput(suiteOf(t, feature))
	require.NoError(t, err)
	var got []service.ScenarioIdentity
	initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^a step$`, func(ctx context.Context) { got = append(got, service.ScenarioIdentityOf(ctx)) })
	}
	decorator := newScenarioIdentityDecorator("01JDZ8AAAAAAAAAAAAAAAAAAAA", "nightly", []service.FeatureFile{feature})

	// Act
	runChained(t, t.Context(), in, (&godogSuiteRunner{}).decorateInitializer(initializer, decorator))

	// Assert
	assert.Equal(t, []service.ScenarioIdentity{{
		ExecutionID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", ExecutionName: "nightly", Collection: "smoke", Feature: "Release", Scenario: "Deploy",
	}}, got)
}
