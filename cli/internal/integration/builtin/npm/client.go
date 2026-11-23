package npm

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/spf13/afero"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// kind is one file the host's clients keep their registries in: where it is, and how it
// becomes a source. A missing file is parsed as empty, so its environment still applies.
type kind struct {
	path  func() (string, error)
	parse func(name string, data []byte) (source, error)
}

var (
	npmrcKind = kind{path: npmrcPath, parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseNpmrc(string(data)), os.Getenv("NPM_CONFIG_REGISTRY")), nil
	}}
	pnpmrcKind = kind{path: pnpmrcPath, parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseNpmrc(string(data)), ""), nil
	}}
	yarnrcYMLKind = kind{path: homeFile(".yarnrc.yml"), parse: func(name string, data []byte) (source, error) {
		return parseYarnrcYML(name, data, os.Getenv("YARN_NPM_REGISTRY_SERVER"), os.Getenv("YARN_NPM_AUTH_TOKEN"))
	}}
	yarnrcKind = kind{path: homeFile(".yarnrc"), parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseYarnrc(string(data)), os.Getenv("YARN_REGISTRY")), nil
	}}
)

// clientKinds are the files each client reads, in order. Auto reads them all.
var clientKinds = map[string][]kind{
	config.ClientNpm:  {npmrcKind},
	config.ClientPnpm: {npmrcKind, pnpmrcKind},
	config.ClientYarn: {yarnrcYMLKind, yarnrcKind, npmrcKind},
	config.ClientAuto: {npmrcKind, pnpmrcKind, yarnrcYMLKind, yarnrcKind},
}

// readChain reads through fs the files of client, once; no client is auto.
func readChain(client string, fs afero.Fs, log *zap.Logger) (chain, error) {
	kinds, ok := clientKinds[client]
	if !ok {
		kinds = clientKinds[config.ClientAuto]
	}
	c := chain{log: log}
	for _, k := range kinds {
		path, err := k.path()
		if err != nil {
			return chain{}, err
		}
		data, err := afero.ReadFile(fs, path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return chain{}, fmt.Errorf("npm config %q: %w", path, err)
		}
		s, err := k.parse(path, data)
		if err != nil {
			return chain{}, err
		}
		c.sources = append(c.sources, s)
	}
	return c, nil
}

// npmrcPath is $NPM_CONFIG_USERCONFIG, else ~/.npmrc.
func npmrcPath() (string, error) {
	if p := os.Getenv("NPM_CONFIG_USERCONFIG"); p != "" {
		return p, nil
	}
	return homeFile(".npmrc")()
}

func homeFile(name string) func() (string, error) {
	return func() (string, error) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("npm config: %w", err)
		}
		return filepath.Join(home, name), nil
	}
}

// pnpmrcPath is pnpm's global rc, which needs the home directory only without
// $XDG_CONFIG_HOME.
func pnpmrcPath() (string, error) {
	xdg := os.Getenv("XDG_CONFIG_HOME")
	home, err := os.UserHomeDir()
	if err != nil && xdg == "" {
		return "", fmt.Errorf("npm config: %w", err)
	}
	return pnpmRCPath(runtime.GOOS, xdg, home), nil
}

func pnpmRCPath(goos, xdg, home string) string {
	switch {
	case xdg != "":
		return filepath.Join(xdg, "pnpm", "rc")
	case goos == "darwin":
		return filepath.Join(home, "Library", "Preferences", "pnpm", "rc")
	}
	return filepath.Join(home, ".config", "pnpm", "rc")
}
