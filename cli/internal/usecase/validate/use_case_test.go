package validate

import (
	"errors"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/delfimarime/hecate/cli/internal/usecase"
)

// assertUnitReport checks a unit's report against want; an expected feature error is
// matched by the text it contains.
func assertUnitReport(t *testing.T, want, got UnitReport) {
	t.Helper()
	assert.Equal(t, want.Unit, got.Unit)
	require.Len(t, got.Features, len(want.Features))
	for i, feature := range want.Features {
		assert.Equal(t, feature.Source, got.Features[i].Source)
		assert.Equal(t, feature.Scenarios, got.Features[i].Scenarios)
		if feature.Err == nil {
			assert.NoError(t, got.Features[i].Err)
			continue
		}
		assert.ErrorContains(t, got.Features[i].Err, feature.Err.Error())
	}
}

func TestUseCaseExecute(t *testing.T) {
	errDiscover := errors.New("orchestrator: absent")
	fs := afero.NewMemMapFs()
	for path, content := range map[string]string{
		"smoke/ok.feature":         "Feature: x\n  Scenario: y\n    Given a\n",
		"smoke/ch1/broken.gherkin": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	} {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	ok := language.Source{Path: "smoke/ok.feature", Book: "smoke", Rel: "ok.feature"}
	broken := language.Source{Path: "smoke/ch1/broken.gherkin", Book: "smoke", Rel: "ch1/broken.gherkin"}
	book := orchestrator.Unit{Book: "smoke", Path: "smoke", Sources: []language.Source{broken, ok}}
	tests := []struct {
		name    string
		units   []orchestrator.Unit
		err     error
		want    *Result
		wantErr error
	}{
		{
			name:  "reports every feature of every unit",
			units: []orchestrator.Unit{book},
			want: &Result{Units: []UnitReport{{Unit: book, Features: []FeatureReport{
				{Source: broken, Err: errors.New("language: smoke/ch1/broken.gherkin")},
				{Source: ok, Scenarios: 1},
			}}}},
		},
		{name: "returns the discovery's error", err: errDiscover, wantErr: errDiscover},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			paths := []string{"smoke"}
			discovery := &orchestrator.MockBasedDiscovery{}
			discovery.On("Discover", paths).Return(tt.units, tt.err).Once()

			// Act
			got, err := NewUseCase(fs, discovery).Execute(t.Context(), Request{Paths: paths})

			// Assert
			discovery.AssertExpectations(t)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Units, len(tt.want.Units))
			for i, unit := range tt.want.Units {
				assertUnitReport(t, unit, got.Units[i])
			}
		})
	}
}

func TestResultValid(t *testing.T) {
	valid := UnitReport{Features: []FeatureReport{{Scenarios: 1}}}
	invalid := UnitReport{Features: []FeatureReport{{Err: errors.New("parser errors")}}}
	tests := []struct {
		name   string
		result *Result
		want   bool
	}{
		{name: "no unit", result: &Result{}, want: true},
		{name: "every unit valid", result: &Result{Units: []UnitReport{valid, valid}}, want: true},
		{name: "one invalid feature makes its unit and the result invalid", result: &Result{Units: []UnitReport{valid, invalid}}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.result.Valid()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var uc usecase.UseCase[Request, *Result]
	app := fx.New(
		fx.NopLogger,
		fx.Provide(afero.NewMemMapFs, func() orchestrator.Discovery { return &orchestrator.MockBasedDiscovery{} }),
		NewFxOptions(),
		fx.Populate(&uc),
	)

	// Act
	err := app.Err()

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, uc)
}
