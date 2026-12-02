package model

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

func TestProjectMergedTypes(t *testing.T) {
	short := config.Type{Type: config.TypeString, MaxLength: new(3)}
	long := config.Type{Type: config.TypeString, MaxLength: new(30)}
	port := config.Type{Type: config.TypeInteger}
	tests := []struct {
		name       string
		project    Project
		configured map[string]config.Type
		want       map[string]config.Type
	}{
		{name: "none", project: Project{}, configured: nil, want: nil},
		{name: "the configuration's only", project: Project{}, configured: map[string]config.Type{"name": short}, want: map[string]config.Type{"name": short}},
		{name: "the project's only", project: Project{Types: map[string]config.Type{"port": port}}, want: map[string]config.Type{"port": port}},
		{
			name:       "the project's type wins",
			project:    Project{Types: map[string]config.Type{"name": long, "port": port}},
			configured: map[string]config.Type{"name": short},
			want:       map[string]config.Type{"name": long, "port": port},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.project.MergedTypes(tt.configured)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
