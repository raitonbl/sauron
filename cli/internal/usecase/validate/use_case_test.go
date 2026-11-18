package validate

import (
	"testing"

	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUseCaseValidate(t *testing.T) {
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "smoke/ok.feature", []byte("Feature: x\n  Scenario: y\n    Given a\n"), 0o600))
	require.NoError(t, afero.WriteFile(fs, "smoke/ch1/broken.gherkin", []byte("Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n"), 0o600))
	require.NoError(t, afero.WriteFile(fs, "single.feature", []byte("Feature: x\n  Scenario: y\n    Given a\n"), 0o600))

	got, err := NewUseCase(fs, orchestrator.NewDiscovery(fs)).Execute(t.Context(), Request{Paths: []string{"smoke", "single.feature"}})

	require.NoError(t, err)
	assert.False(t, got.Valid())
	require.Len(t, got.Units, 2)

	book := got.Units[0]
	assert.Equal(t, "smoke", book.Unit.Book)
	assert.False(t, book.Valid(), "one invalid feature makes the whole book invalid")
	require.Len(t, book.Features, 2)
	assert.Equal(t, "smoke/ch1/broken.gherkin", book.Features[0].Source.Path)
	assert.Error(t, book.Features[0].Err)
	assert.Equal(t, "smoke/ok.feature", book.Features[1].Source.Path)
	assert.NoError(t, book.Features[1].Err)
	assert.Equal(t, 1, book.Features[1].Scenarios)

	assert.False(t, got.Units[1].Unit.IsBook())
	assert.True(t, got.Units[1].Valid())
}

func TestUseCaseValidateRejectsMissingPath(t *testing.T) {
	fs := afero.NewMemMapFs()
	_, err := NewUseCase(fs, orchestrator.NewDiscovery(fs)).Execute(t.Context(), Request{Paths: []string{"absent"}})
	assert.Error(t, err)
}
