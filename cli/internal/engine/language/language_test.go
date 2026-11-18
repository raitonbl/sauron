package language

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	fs := afero.NewMemMapFs()
	for path, content := range map[string]string{
		"deploy.feature": "Feature: Deploy\n  Scenario Outline: Deploy on <service>\n    Given service \"<service>\"\n\n    Examples:\n      | service         |\n      | internal-gitlab |\n      | github-org      |\n",
		"empty.feature":  "",
		"broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	} {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	tests := []struct {
		name      string
		path      string
		wantNames []string
		wantErr   string
	}{
		{name: "an outline compiles one scenario per row", path: "deploy.feature", wantNames: []string{"Deploy on internal-gitlab", "Deploy on github-org"}},
		{name: "an empty file has no scenario", path: "empty.feature"},
		{name: "a syntax error names the file", path: "broken.feature", wantErr: "language: broken.feature"},
		{name: "a missing file", path: "absent.feature", wantErr: "language: open absent.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := Source{Path: tt.path, Rel: tt.path}

			// Act
			got, err := Parse(fs, src)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, src, got.Source)
			var names []string
			for _, p := range got.Pickles {
				names = append(names, p.Name)
			}
			assert.Equal(t, tt.wantNames, names)
		})
	}
}

func TestScenarioLine(t *testing.T) {
	tests := []struct {
		name     string
		scenario Scenario
		want     int64
	}{
		{name: "no pickle", scenario: Scenario{}, want: 0},
		{name: "no location", scenario: Scenario{Pickle: &messages.Pickle{}}, want: 0},
		{name: "its location's line", scenario: Scenario{Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.scenario.Line()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
