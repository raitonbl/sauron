package language

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const outline = `Feature: Deploy
  Scenario Outline: Deploy on <service>
    Given the project "group/x" on service "<service>"
    When a merge request is opened from "develop" to "main"
    Then a workflow should be triggered

    Examples:
      | service         |
      | internal-gitlab |
      | github-org      |
`

func newSuite(t *testing.T, files map[string]string) afero.Fs {
	t.Helper()
	fs := afero.NewMemMapFs()
	for path, content := range files {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	return fs
}

func TestParse(t *testing.T) {
	fs := newSuite(t, map[string]string{
		"deploy.feature": outline,
		"empty.feature":  "",
		"broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	})

	t.Run("outline compiles one scenario per row", func(t *testing.T) {
		src := Source{Path: "deploy.feature", Rel: "deploy.feature"}
		got, err := Parse(fs, src)
		require.NoError(t, err)
		assert.Equal(t, src, got.Source)
		assert.NotEmpty(t, got.Contents)
		require.Len(t, got.Pickles, 2)
		assert.Equal(t, "Deploy on internal-gitlab", got.Pickles[0].Name)
		require.Len(t, got.Pickles[1].Steps, 3)
		assert.Equal(t, `the project "group/x" on service "github-org"`, got.Pickles[1].Steps[0].Text)
		assert.Positive(t, Scenario{Source: src, Pickle: got.Pickles[1]}.Line())
	})

	t.Run("empty file has no scenarios", func(t *testing.T) {
		got, err := Parse(fs, Source{Path: "empty.feature"})
		require.NoError(t, err)
		assert.Empty(t, got.Pickles)
	})

	t.Run("syntax error names the file", func(t *testing.T) {
		_, err := Parse(fs, Source{Path: "broken.feature"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "broken.feature")
	})
}
