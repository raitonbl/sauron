package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
)

func TestProjectServiceSavePreset(t *testing.T) {
	tests := []struct {
		name    string
		project string
		files   map[string]string
		changes []execservice.ValueChange
		file    string
		want    string
		journal []string
	}{
		{
			name: "a local project's preset file is created", project: "alpha",
			changes: []execservice.ValueChange{set("environment", config.TypeString, "staging"), set("retries", config.TypeInteger, "3")},
			file:    "alpha/staging.preset.yaml",
			want:    "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\nspec:\n  environment: staging\n  retries: 3\n",
		},
		{
			name: "a YAML preset keeps its comments; a value is removed", project: "alpha",
			files: map[string]string{"alpha/staging.preset.yaml": "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\n" +
				"spec:\n  environment: dev # stage\n  old: x\n"},
			changes: []execservice.ValueChange{set("environment", config.TypeString, "staging"), unset("old")},
			file:    "alpha/staging.preset.yaml",
			want:    "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\nspec:\n  environment: staging # stage\n",
		},
		{
			name:    "a JSON preset stays JSON",
			project: "alpha",
			files:   map[string]string{"alpha/staging.preset.json": `{"apiVersion":"sauron.raitonbl.github.io/v1","kind":"Preset","spec":{}}`},
			changes: []execservice.ValueChange{set("debug", config.TypeBoolean, "true")},
			file:    "alpha/staging.preset.json",
			want:    "{\n  \"apiVersion\": \"sauron.raitonbl.github.io/v1\",\n  \"kind\": \"Preset\",\n  \"spec\": {\n    \"debug\": true\n  }\n}\n",
		},
		{
			name: "a Git project's preset is written in its clone's sub-path, under the clone's lock", project: "gamma",
			changes: []execservice.ValueChange{set("environment", config.TypeString, "staging")},
			file:    "gamma/features/staging.preset.yaml",
			want:    "apiVersion: sauron.raitonbl.github.io/v1\nkind: Preset\nspec:\n  environment: staging\n",
			journal: []string{"lock gamma", "unlock gamma"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			projects := filepath.Join(home, "projects")
			writeFiles(t, projects, tt.files)
			s, j := newJournaledService(t, home, nil)

			// Act
			err := s.SavePreset(t.Context(), tt.project, "staging", tt.changes)

			// Assert
			require.NoError(t, err)
			got, err := os.ReadFile(filepath.Join(projects, filepath.FromSlash(tt.file)))
			require.NoError(t, err)
			assert.Equal(t, tt.want, string(got))
			assert.Equal(t, tt.journal, j.events)
		})
	}
}

func TestProjectServiceRenamePreset(t *testing.T) {
	tests := []struct {
		name    string
		files   map[string]string
		want    string
		wantErr error
	}{
		{name: "the file is renamed, its extension kept", files: map[string]string{"alpha/staging.preset.json": "{}"}, want: "alpha/stage.preset.json"},
		{name: "no file of that preset", wantErr: execservice.ErrPresetNotFound},
		{
			name:    "the new name has a file",
			files:   map[string]string{"alpha/staging.preset.yaml": "spec: {}\n", "alpha/stage.preset.json": "{}"},
			want:    "alpha/staging.preset.yaml",
			wantErr: execservice.ErrPresetExists,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			projects := filepath.Join(home, "projects")
			writeFiles(t, projects, tt.files)
			s := newTestService(t, home, nil)

			// Act
			err := s.RenamePreset(t.Context(), "alpha", "staging", "stage")

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
				assert.NoFileExists(t, filepath.Join(projects, "alpha", "staging.preset.json"))
			}
			if tt.want != "" {
				assert.FileExists(t, filepath.Join(projects, filepath.FromSlash(tt.want)))
			}
		})
	}
}

func TestProjectServiceRemovePreset(t *testing.T) {
	tests := []struct {
		name    string
		project string
		files   map[string]string
		wantErr error
	}{
		{name: "a local project's preset file", project: "alpha", files: map[string]string{"alpha/staging.preset.yaml": "spec: {}\n"}},
		{name: "a Git project's preset file", project: "gamma", files: map[string]string{"gamma/features/staging.preset.yaml": "spec: {}\n"}},
		{name: "no file of that preset", project: "alpha", wantErr: execservice.ErrPresetNotFound},
		{name: "no such project", project: "nope", wantErr: execservice.ErrProjectNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			home := arrangeProjects(t)
			projects := filepath.Join(home, "projects")
			writeFiles(t, projects, tt.files)
			s, _ := newJournaledService(t, home, nil)

			// Act
			err := s.RemovePreset(t.Context(), tt.project, "staging")

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			for file := range tt.files {
				assert.NoFileExists(t, filepath.Join(projects, filepath.FromSlash(file)))
			}
		})
	}
}
