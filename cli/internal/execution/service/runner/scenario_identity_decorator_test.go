package runner

import (
	"context"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestScenarioIdentityDecorator(t *testing.T) {
	// Arrange
	feature := newFeature(t, "release.feature", "Feature: Release\n  Scenario: Deploy\n    Given a step\n")
	feature.Source.Project = "smoke"
	in, err := newGodogSuiteInput(suiteOf(t, feature))
	require.NoError(t, err)
	var got []model.ScenarioIdentity
	initializer := func(_ service.FeatureWorkDirFunc, _ service.ActivityReporter, sc *godog.ScenarioContext) {
		sc.Step(`^a step$`, func(ctx context.Context) { got = append(got, model.ScenarioIdentityOf(ctx)) })
	}
	decorator := newScenarioIdentityDecorator("01JDZ8AAAAAAAAAAAAAAAAAAAA", "nightly", []model.FeatureFile{feature})

	// Act
	runChained(t, t.Context(), in, (&godogSuiteRunner{}).decorateInitializer(initializer, decorator))

	// Assert
	assert.Equal(t, []model.ScenarioIdentity{{
		ExecutionID: "01JDZ8AAAAAAAAAAAAAAAAAAAA", ExecutionName: "nightly", Project: "smoke", Feature: "Release", Scenario: "Deploy",
	}}, got)
}
