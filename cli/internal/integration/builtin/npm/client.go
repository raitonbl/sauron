package npm

import (
	"errors"
	"fmt"
	"os"

	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

type hostPaths struct {
	npmrc, pnpmrc, yarnrc, yarnrcYML string
}

// A missing file is parsed as empty, so its environment still applies.
type configFile struct {
	path  func(hostPaths) string
	parse func(name string, data []byte) (source, error)
}

var (
	npmrcKind = configFile{path: func(p hostPaths) string { return p.npmrc }, parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseNpmrc(string(data)), os.Getenv("NPM_CONFIG_REGISTRY")), nil
	}}
	pnpmrcKind = configFile{path: func(p hostPaths) string { return p.pnpmrc }, parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseNpmrc(string(data)), ""), nil
	}}
	yarnrcYMLKind = configFile{path: func(p hostPaths) string { return p.yarnrcYML }, parse: func(name string, data []byte) (source, error) {
		return parseYarnrcYML(name, data, os.Getenv("YARN_NPM_REGISTRY_SERVER"), os.Getenv("YARN_NPM_AUTH_TOKEN"))
	}}
	yarnrcKind = configFile{path: func(p hostPaths) string { return p.yarnrc }, parse: func(name string, data []byte) (source, error) {
		return entriesSource(name, parseYarnrc(string(data)), os.Getenv("YARN_REGISTRY")), nil
	}}
)

// clientKinds are the files each client reads, in order. Auto reads them all.
var clientKinds = map[string][]configFile{
	config.ClientNpm:  {npmrcKind},
	config.ClientPnpm: {npmrcKind, pnpmrcKind},
	config.ClientYarn: {yarnrcYMLKind, yarnrcKind, npmrcKind},
	config.ClientAuto: {npmrcKind, pnpmrcKind, yarnrcYMLKind, yarnrcKind},
}

// readChain reads the files of client, once; no client is auto.
func readChain(client string, paths hostPaths, log *zap.Logger) (chain, error) {
	kinds, ok := clientKinds[client]
	if !ok {
		kinds = clientKinds[config.ClientAuto]
	}
	c := chain{log: log}
	for _, k := range kinds {
		path := k.path(paths)
		data, err := os.ReadFile(path)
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
