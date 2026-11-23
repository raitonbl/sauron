package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistriesValidate(t *testing.T) {
	valid := Registries{Npm: NpmRegistry{Client: ClientAuto}, Container: ContainerRegistry{Provider: ProviderDocker}}
	with := func(change func(*Registries)) Registries {
		r := valid
		change(&r)
		return r
	}
	servers := map[string]Server{"nexus": {URL: "https://nexus.local/repository/maven-public/"}}
	tests := []struct {
		name       string
		registries Registries
		wantErr    []string
	}{
		{name: "the public registries and docker", registries: valid},
		{name: "podman", registries: with(func(r *Registries) { r.Container.Provider = ProviderPodman })},
		{name: "a maven server declared under http.servers", registries: with(func(r *Registries) { r.Maven.Server = "nexus" })},
		{name: "an npm server declared under http.servers", registries: with(func(r *Registries) { r.Npm.Server = "nexus" })},
		{
			name:       "a maven server not declared",
			registries: with(func(r *Registries) { r.Maven.Server = "artifactory" }),
			wantErr:    []string{`registries.maven.server "artifactory": not a server of http.servers`},
		},
		{
			name:       "an npm server not declared",
			registries: with(func(r *Registries) { r.Npm.Server = "verdaccio" }),
			wantErr:    []string{`registries.npm.server "verdaccio": not a server of http.servers`},
		},
		{name: "the npm client npm", registries: with(func(r *Registries) { r.Npm.Client = ClientNpm })},
		{name: "the npm client pnpm", registries: with(func(r *Registries) { r.Npm.Client = ClientPnpm })},
		{name: "the npm client yarn", registries: with(func(r *Registries) { r.Npm.Client = ClientYarn })},
		{
			name:       "another npm client",
			registries: with(func(r *Registries) { r.Npm.Client = "bun" }),
			wantErr:    []string{`registries.npm.client "bun" is not auto, npm, pnpm or yarn`},
		},
		{name: "no npm client is auto", registries: with(func(r *Registries) { r.Npm.Client = "" })},
		{
			name:       "another provider",
			registries: with(func(r *Registries) { r.Container.Provider = "containerd" }),
			wantErr:    []string{`registries.container.provider "containerd" is not docker or podman`},
		},
		{name: "no provider", registries: Registries{}, wantErr: []string{`registries.container.provider "" is not docker or podman`}},
		{
			name:       "every failure is reported",
			registries: Registries{Maven: Registry{Server: "a"}, Npm: NpmRegistry{Registry: Registry{Server: "b"}, Client: "bun"}},
			wantErr:    []string{"registries.maven.server", "registries.npm.server", "registries.npm.client", "registries.container.provider"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.registries

			// Act
			err := r.validate(servers)

			// Assert
			if len(tt.wantErr) == 0 {
				require.NoError(t, err)
				return
			}
			for _, want := range tt.wantErr {
				assert.ErrorContains(t, err, want)
			}
		})
	}
}

func TestRegistriesPublic(t *testing.T) {
	tests := []struct {
		name       string
		registries Registries
		want       map[string]any
	}{
		{
			name: "empty",
			want: map[string]any{
				"maven":     map[string]any{"server": "", "pull_wait": "0s"},
				"npm":       map[string]any{"server": "", "pull_wait": "0s", "client": ""},
				"container": map[string]any{"provider": "", "pull_wait": "0s", "platform": ""},
			},
		},
		{
			name: "every key set",
			registries: Registries{
				Maven:     Registry{Server: "nexus", PullWait: 5 * time.Minute},
				Npm:       NpmRegistry{Registry: Registry{Server: "npm_internal", PullWait: time.Minute}, Client: ClientYarn},
				Container: ContainerRegistry{Provider: ProviderPodman, PullWait: 2 * time.Minute, Platform: "linux/arm64"},
			},
			want: map[string]any{
				"maven":     map[string]any{"server": "nexus", "pull_wait": "5m0s"},
				"npm":       map[string]any{"server": "npm_internal", "pull_wait": "1m0s", "client": "yarn"},
				"container": map[string]any{"provider": "podman", "pull_wait": "2m0s", "platform": "linux/arm64"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := tt.registries

			// Act
			got := r.public()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
