package config

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveHostFiles(t *testing.T) {
	errNoHome := errors.New("$HOME is not defined")
	relative, err := filepath.Abs(filepath.Join("conf", "netrc"))
	require.NoError(t, err)
	underHome := HostFiles{
		Netrc:         "/home/u/.netrc",
		MavenSettings: "/home/u/.m2/settings.xml",
		Npmrc:         "/home/u/.npmrc",
		Pnpmrc:        "/home/u/.config/pnpm/rc",
		Yarnrc:        "/home/u/.yarnrc",
		YarnrcYML:     "/home/u/.yarnrc.yml",
	}
	with := func(change func(*HostFiles)) HostFiles {
		h := underHome
		change(&h)
		return h
	}
	tests := []struct {
		name    string
		env     map[string]string
		goos    string
		homeErr error
		want    HostFiles
		wantErr error
	}{
		{name: "nothing set: each file under the home directory", goos: "linux", want: underHome},
		{
			name: "each variable set",
			goos: "linux",
			env:  map[string]string{"NETRC": "/etc/netrc", "MAVEN_SETTINGS": "/etc/m2.xml", "NPM_CONFIG_USERCONFIG": "/etc/npmrc", "XDG_CONFIG_HOME": "/xdg"},
			want: with(func(h *HostFiles) {
				h.Netrc, h.MavenSettings, h.Npmrc, h.Pnpmrc = "/etc/netrc", "/etc/m2.xml", "/etc/npmrc", "/xdg/pnpm/rc"
			}),
		},
		{name: "a variable set but empty is unset", goos: "linux", env: map[string]string{"NETRC": ""}, want: underHome},
		{name: "~ is the home directory", goos: "linux", env: map[string]string{"NETRC": "~/conf/netrc", "XDG_CONFIG_HOME": "~"}, want: with(func(h *HostFiles) {
			h.Netrc, h.Pnpmrc = "/home/u/conf/netrc", "/home/u/pnpm/rc"
		})},
		{name: "a relative path is made absolute", goos: "linux", env: map[string]string{"NETRC": "conf/netrc"}, want: with(func(h *HostFiles) { h.Netrc = relative })},
		{name: "pnpm's rc on macOS without XDG", goos: "darwin", want: with(func(h *HostFiles) { h.Pnpmrc = "/home/u/Library/Preferences/pnpm/rc" })},
		{name: "an unknown home directory leaves its files unresolved", goos: "linux", homeErr: errNoHome, want: HostFiles{}},
		{
			name: "an unknown home directory keeps the paths that do not need it", goos: "linux", homeErr: errNoHome,
			env:  map[string]string{"NETRC": "/etc/netrc", "XDG_CONFIG_HOME": "/xdg"},
			want: HostFiles{Netrc: "/etc/netrc", Pnpmrc: "/xdg/pnpm/rc"},
		},
		{name: "a ~ path needs the home directory", goos: "linux", env: map[string]string{"NETRC": "~/netrc"}, homeErr: errNoHome, wantErr: errNoHome},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			getenv := func(key string) string { return tt.env[key] }
			home := func() (string, error) { return "/home/u", tt.homeErr }

			// Act
			got, err := resolveHostFiles(getenv, home, tt.goos)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, "config: host:")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPnpmRCPath(t *testing.T) {
	tests := []struct {
		name string
		goos string
		xdg  string
		want string
	}{
		{name: "the XDG directory", goos: "linux", xdg: "/xdg", want: "/xdg/pnpm/rc"},
		{name: "the XDG directory wins on macOS", goos: "darwin", xdg: "/xdg", want: "/xdg/pnpm/rc"},
		{name: "linux without XDG", goos: "linux", want: "/home/.config/pnpm/rc"},
		{name: "macOS without XDG", goos: "darwin", want: "/home/Library/Preferences/pnpm/rc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := pnpmRCPath(tt.goos, tt.xdg, "/home")

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
