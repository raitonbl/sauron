package model

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestProjectLocation(t *testing.T) {
	tests := []struct {
		name    string
		project Project
		want    string
	}{
		{name: "a local project's folder", project: Project{Kind: ProjectKindLocal, Path: "/home/dev/.sauron/projects/smoke"}, want: "/home/dev/.sauron/projects/smoke"},
		{name: "a Git project's URI", project: Project{Kind: ProjectKindGit, Path: "/tmp/clone", URI: "https://example.com/a.git"}, want: "https://example.com/a.git"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.project.Location()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProjectParameterValues(t *testing.T) {
	p := Project{
		Parameters: map[string]config.Parameter{
			"env":      {Type: config.Type{Type: config.TypeString}, Default: "dev"},
			"replicas": {Type: config.Type{Type: config.TypeInteger}, Default: 2.0},
			"region":   {Type: config.Type{Type: config.TypeString}},
		},
		Values: map[string]string{"env": "staging", "token": "t"},
	}
	tests := []struct {
		name    string
		project Project
		given   map[string]string
		want    map[string]string
	}{
		{name: "nothing to read", project: Project{}, given: nil, want: map[string]string{}},
		{
			name:    "the values file over the index default",
			project: p,
			want:    map[string]string{"env": "staging", "replicas": "2", "token": "t"},
		},
		{
			name:    "a given value over the values file",
			project: p,
			given:   map[string]string{"env": "prod", "region": "eu"},
			want:    map[string]string{"env": "prod", "replicas": "2", "region": "eu", "token": "t"},
		},
		{
			name:    "a blank given value is not a value",
			project: p,
			given:   map[string]string{"env": "  ", "replicas": ""},
			want:    map[string]string{"env": "staging", "replicas": "2", "token": "t"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.project.ParameterValues(tt.given)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProjectParameterValuesKeepsTheGivenMap(t *testing.T) {
	// Arrange
	given := map[string]string{"env": ""}
	p := Project{Values: map[string]string{"env": "dev"}}

	// Act
	_ = p.ParameterValues(given)

	// Assert
	assert.Equal(t, map[string]string{"env": ""}, given)
}

func TestProjectPresetParameterValues(t *testing.T) {
	p := Project{
		Parameters: map[string]config.Parameter{"env": {Type: config.Type{Type: config.TypeString}, Default: "dev"}, "region": {Type: config.Type{Type: config.TypeString}, Default: "eu"}},
		Values:     map[string]string{"env": "staging", "pods": "1"},
		Presets:    map[string]Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"env": "prod", "pods": "3", "extra": "x"}}},
	}
	tests := []struct {
		name    string
		project Project
		given   map[string]string
		want    map[string]map[string]string
	}{
		{name: "no preset", project: Project{Values: p.Values}, want: nil},
		{
			name:    "the preset over the values file and the default, an undeclared parameter included",
			project: p,
			want:    map[string]map[string]string{"prod": {"env": "prod", "pods": "3", "extra": "x", "region": "eu"}},
		},
		{
			name:    "a given value over the preset",
			project: p,
			given:   map[string]string{"env": "qa", "pods": " "},
			want:    map[string]map[string]string{"prod": {"env": "qa", "pods": "3", "extra": "x", "region": "eu"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.project.PresetParameterValues(tt.given)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestProjectFillPresets(t *testing.T) {
	fill := func(_ context.Context, text string) (string, error) {
		if text == "{{ .Git.Branch }}" {
			return "", errors.New(".Git.Branch is known only to a run")
		}
		return strings.ReplaceAll(text, "{{ .HTTP.Servers.nexus.URL }}", "https://nexus.local"), nil
	}
	tests := []struct {
		name         string
		project      Project
		wantPresets  map[string]Preset
		wantProblems map[string]string
	}{
		{name: "no preset", project: Project{Name: "p"}},
		{
			name:    "a value filled, what the file holds kept",
			project: Project{Presets: map[string]Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"url": "{{ .HTTP.Servers.nexus.URL }}/repo", "env": "prod"}}}},
			wantPresets: map[string]Preset{"prod": {
				File:   "prod.preset.yaml",
				Values: map[string]string{"url": "https://nexus.local/repo", "env": "prod"},
				Raw:    map[string]string{"url": "{{ .HTTP.Servers.nexus.URL }}/repo", "env": "prod"},
			}},
		},
		{
			name:        "a preset filled already, kept as is",
			project:     Project{Presets: map[string]Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"url": "{{ .Git.Branch }}"}, Raw: map[string]string{"url": "x"}}}},
			wantPresets: map[string]Preset{"prod": {File: "prod.preset.yaml", Values: map[string]string{"url": "{{ .Git.Branch }}"}, Raw: map[string]string{"url": "x"}}},
		},
		{
			name: "a value refused: the preset leaves, its file gets the problem",
			project: Project{
				Presets:  map[string]Preset{"dev": {File: "dev.preset.yaml", Values: map[string]string{"branch": "{{ .Git.Branch }}", "env": "dev"}}, "qa": {File: "qa.preset.yaml", Values: map[string]string{"env": "qa"}}},
				Problems: map[string]error{"index.yaml": errors.New("spec is not a mapping")},
			},
			wantPresets:  map[string]Preset{"qa": {File: "qa.preset.yaml", Values: map[string]string{"env": "qa"}, Raw: map[string]string{"env": "qa"}}},
			wantProblems: map[string]string{"index.yaml": "spec is not a mapping", "dev.preset.yaml": `parameter "branch": .Git.Branch is known only to a run`},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := tt.project

			// Act
			p.FillPresets(t.Context(), fill)

			// Assert
			assert.Equal(t, tt.wantPresets, p.Presets)
			require.Len(t, p.Problems, len(tt.wantProblems))
			for file, want := range tt.wantProblems {
				assert.EqualError(t, p.Problems[file], want)
			}
		})
	}
}
