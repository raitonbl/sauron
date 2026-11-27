package config

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"
)

// A file need not exist: what a missing one means is the tool's to say. Without a home
// directory the files under it are "", which is a missing file.
type Host struct {
	Netrc         string
	MavenSettings string
	Npmrc         string
	Pnpmrc        string
	Yarnrc        string
	YarnrcYML     string
}

func resolveHost(getenv func(string) string, home func() (string, error), goos string) (Host, error) {
	dir, homeErr := home()
	if homeErr != nil {
		dir = ""
	}
	var err error
	underHome := func(elem ...string) string { return under(dir, elem...) }
	variable := func(name, fallback string) string {
		value := getenv(name)
		switch {
		case value == "":
			return fallback
		case value == "~" || strings.HasPrefix(value, "~/"):
			err = cmp.Or(err, homeErr)
			return underHome(value[1:])
		}
		abs, absErr := filepath.Abs(value)
		err = cmp.Or(err, absErr)
		return abs
	}
	h := Host{
		Netrc:         variable("NETRC", underHome(".netrc")),
		MavenSettings: variable("MAVEN_SETTINGS", underHome(".m2", "settings.xml")),
		Npmrc:         variable("NPM_CONFIG_USERCONFIG", underHome(".npmrc")),
		Pnpmrc:        pnpmRCPath(goos, variable("XDG_CONFIG_HOME", ""), dir),
		Yarnrc:        underHome(".yarnrc"),
		YarnrcYML:     underHome(".yarnrc.yml"),
	}
	if err != nil {
		return Host{}, fmt.Errorf("config: host: %w", err)
	}
	return h, nil
}

// under is elem below home, or "" when there is no home directory.
func under(home string, elem ...string) string {
	if home == "" {
		return ""
	}
	return filepath.Join(append([]string{home}, elem...)...)
}

// pnpmRCPath is pnpm's global rc, which needs the home directory only without
// $XDG_CONFIG_HOME.
func pnpmRCPath(goos, xdg, home string) string {
	switch {
	case xdg != "":
		return filepath.Join(xdg, "pnpm", "rc")
	case goos == "darwin":
		return under(home, "Library", "Preferences", "pnpm", "rc")
	}
	return under(home, ".config", "pnpm", "rc")
}
