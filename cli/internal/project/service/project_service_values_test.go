package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

func set(name, typ, value string) execservice.ValueChange {
	return execservice.ValueChange{Name: name, Type: typ, Value: &value}
}

func unset(name string) execservice.ValueChange {
	return execservice.ValueChange{Name: name, Type: config.TypeString}
}

func TestProjectServiceSaveValuesOfALocalProject(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		changes []execservice.ValueChange
		file    string
		want    string
	}{
		{
			name: "a YAML file keeps its comments and order; each value is written as its type",
			files: map[string]string{"values.yaml": "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\n" +
				"# shared by every run\nspec:\n  environment: dev # where it deploys\n  retries: 3\n  region: eu\n"},
			changes: []execservice.ValueChange{
				set("environment", config.TypeString, "staging"), unset("retries"), set("count", config.TypeString, "5"),
				set("enabled", config.TypeBoolean, "TRUE"), set("ratio", config.TypeNumber, "0.5"), set("replicas", config.TypeInteger, "2"),
			},
			file: "values.yaml",
			want: "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\n# shared by every run\nspec:\n" +
				"  environment: staging # where it deploys\n  region: eu\n  count: \"5\"\n  enabled: true\n  ratio: 0.5\n  replicas: 2\n",
		},
		{
			name:    "no values file: values.yaml is created",
			changes: []execservice.ValueChange{set("retries", config.TypeInteger, "5")},
			file:    "values.yaml",
			want:    "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\nspec:\n  retries: 5\n",
		},
		{
			name:    "an empty spec grows as a block",
			files:   map[string]string{"values.yaml": "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\nspec: {}\n"},
			changes: []execservice.ValueChange{set("env", config.TypeString, "dev")},
			file:    "values.yaml",
			want:    "apiVersion: sauron.raitonbl.github.io/v1\nkind: Values\nspec:\n  env: dev\n",
		},
		{
			name:    "a JSON file stays JSON",
			files:   map[string]string{"values.json": `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Values","spec":{"env":"dev","old":1}}`},
			changes: []execservice.ValueChange{set("retries", config.TypeInteger, "5"), set("debug", config.TypeBoolean, "false"), unset("old")},
			file:    "values.json",
			want: "{\n  \"apiVersion\": \"sauron.raitonbl.github.io/v1\",\n  \"kind\": \"Values\",\n  \"spec\": {\n" +
				"    \"debug\": false,\n    \"env\": \"dev\",\n    \"retries\": 5\n  }\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, projects := newHome(t)
			writeFiles(t, projects, map[string]string{"alpha/index.yaml": "description: alpha\n"})
			writeFiles(t, filepath.Join(projects, "alpha"), tt.files)
			s := newTestService(t, home, nil)

			// Act
			err := s.SaveValues(t.Context(), "alpha", tt.changes)

			// Assert
			require.NoError(t, err)
			got, err := os.ReadFile(filepath.Join(projects, "alpha", tt.file))
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
			assert.NoFileExists(t, filepath.Join(projects, "alpha", "."+tt.file+".tmp"))
		})
	}
}

func TestProjectServiceSaveValuesRefused(t *testing.T) {
	tests := []struct {
		name    string
		project string
		files   map[string]string
		wantErr error
	}{
		{name: "no such project", project: "nope", wantErr: execservice.ErrProjectNotFound},
		{name: "both values files", project: "alpha", files: map[string]string{"alpha/values.yaml": "spec: {}\n", "alpha/values.json": "{}"}},
		{name: "a values file that is not a mapping", project: "alpha", files: map[string]string{"alpha/values.yaml": "- a\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home, projects := newHome(t)
			writeFiles(t, projects, map[string]string{"alpha/index.yaml": "description: alpha\n"})
			writeFiles(t, projects, tt.files)
			s := newTestService(t, home, nil)

			// Act
			err := s.SaveValues(t.Context(), tt.project, []execservice.ValueChange{set("env", config.TypeString, "dev")})

			// Assert
			require.Error(t, err)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

func TestProjectServiceSaveValuesOfAGitProjectGoToItsMarker(t *testing.T) {
	// Arrange
	home := arrangeProjects(t)
	clone := filepath.Join(home, "projects", "gamma")
	writeFiles(t, clone, map[string]string{"features/values.yaml": "region: eu\nenv: dev\n"})
	s, journal := newJournaledService(t, home, nil)

	// Act
	err := s.SaveValues(t.Context(), "gamma", []execservice.ValueChange{set("env", config.TypeString, "prod"), set("tier", config.TypeString, "gold")})
	require.NoError(t, err)
	err = s.SaveValues(t.Context(), "gamma", []execservice.ValueChange{unset("tier")})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"lock gamma", "unlock gamma", "lock gamma", "unlock gamma"}, journal.events)
	marker, err := git.ReadMarker(clone)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"env": "prod"}, marker.Values)
	assert.Equal(t, "https://example.com/r.git", marker.URI, "the rest of the marker stays")
	data, err := os.ReadFile(filepath.Join(clone, "features", "values.yaml"))
	require.NoError(t, err)
	assert.Equal(t, "region: eu\nenv: dev\n", string(data), "the repository's file is untouched")
	src, err := s.source("gamma")
	require.NoError(t, err)
	defer func() { _ = src.Close() }()
	assert.Equal(t, map[string]string{"region": "eu", "env": "prod"}, src.Values, "the marker's values win over the file's")
	assert.Equal(t, []string{"env"}, src.WebValues)
}
