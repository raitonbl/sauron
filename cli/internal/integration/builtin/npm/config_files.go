package npm

import (
	"errors"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type hostPaths struct {
	npmrc, pnpmrc, yarnrc, yarnrcYML string
}

// A missing file is parsed as empty, so its environment still applies.
type configFileKind struct {
	path  func(hostPaths) string
	parse func(name string, data []byte) (configSource, error)
}

var (
	npmrcKind = configFileKind{path: func(p hostPaths) string { return p.npmrc }, parse: func(name string, data []byte) (configSource, error) {
		return sourceFromNpmrcEntries(name, parseNpmrc(string(data)), os.Getenv("NPM_CONFIG_REGISTRY")), nil
	}}
	pnpmrcKind = configFileKind{path: func(p hostPaths) string { return p.pnpmrc }, parse: func(name string, data []byte) (configSource, error) {
		return sourceFromNpmrcEntries(name, parseNpmrc(string(data)), ""), nil
	}}
	yarnrcYMLKind = configFileKind{path: func(p hostPaths) string { return p.yarnrcYML }, parse: func(name string, data []byte) (configSource, error) {
		return parseYarnrcYML(name, data, os.Getenv("YARN_NPM_REGISTRY_SERVER"), os.Getenv("YARN_NPM_AUTH_TOKEN"))
	}}
	yarnrcKind = configFileKind{path: func(p hostPaths) string { return p.yarnrc }, parse: func(name string, data []byte) (configSource, error) {
		return sourceFromNpmrcEntries(name, parseYarnClassicRc(string(data)), os.Getenv("YARN_REGISTRY")), nil
	}}
)

// The files each client reads, in order. Auto reads them all.
var configFileKindsByClient = map[string][]configFileKind{
	config.ClientNpm:  {npmrcKind},
	config.ClientPnpm: {npmrcKind, pnpmrcKind},
	config.ClientYarn: {yarnrcYMLKind, yarnrcKind, npmrcKind},
	config.ClientAuto: {npmrcKind, pnpmrcKind, yarnrcYMLKind, yarnrcKind},
}

// An unknown client reads as auto.
func readChain(client string, paths hostPaths, log *zap.Logger) (configChain, error) {
	kinds, ok := configFileKindsByClient[client]
	if !ok {
		kinds = configFileKindsByClient[config.ClientAuto]
	}
	c := configChain{log: log}
	for _, k := range kinds {
		path := k.path(paths)
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return configChain{}, fmt.Errorf("npm config %q: %w", path, err)
		}
		s, err := k.parse(path, data)
		if err != nil {
			return configChain{}, err
		}
		c.sources = append(c.sources, s)
	}
	return c, nil
}
