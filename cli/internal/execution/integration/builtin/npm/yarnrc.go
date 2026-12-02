package npm

import (
	"cmp"
	"encoding/base64"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

type yarnAuth struct {
	NpmAuthToken string `yaml:"npmAuthToken"`
	NpmAuthIdent string `yaml:"npmAuthIdent"`
}

type yarnrcYML struct {
	yarnAuth      `yaml:",inline"`
	NpmRegistries map[string]yarnAuth `yaml:"npmRegistries"`
	NpmScopes     map[string]struct {
		yarnAuth          `yaml:",inline"`
		NpmRegistryServer string `yaml:"npmRegistryServer"`
	} `yaml:"npmScopes"`
	NpmRegistryServer string `yaml:"npmRegistryServer"`
}

// registryEnv and tokenEnv ($YARN_NPM_REGISTRY_SERVER, $YARN_NPM_AUTH_TOKEN) beat the file's
// top-level keys. A package takes the credential of its scope, else of its registry, else the top-level
// one. Maps are read in key order, so every run agrees.
func parseYarnrcYML(name string, data []byte, registryEnv, tokenEnv string) (configSource, error) {
	var doc yarnrcYML
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return configSource{}, fmt.Errorf("yarnrc %q: %w", name, err)
	}
	s := newSource(name)
	s.defaultRegistry = cmp.Or(registryEnv, doc.NpmRegistryServer)
	fallback := cmp.Or(s.defaultRegistry, publicRegistry)
	registries := []string{fallback}
	for _, scope := range slices.Sorted(maps.Keys(doc.NpmScopes)) {
		sc := doc.NpmScopes[scope]
		if sc.NpmRegistryServer != "" {
			s.registryByScope["@"+scope] = sc.NpmRegistryServer
			registries = append(registries, sc.NpmRegistryServer)
		}
		if cred := yarnCredential(sc.yarnAuth); cred != nil {
			s.credentials = append(s.credentials, registryCredential{scope: "@" + scope, registry: cmp.Or(sc.NpmRegistryServer, fallback), credential: cred})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(doc.NpmRegistries)) {
		if cred := yarnCredential(doc.NpmRegistries[key]); cred != nil {
			s.credentials = append(s.credentials, registryCredential{registry: registryURL(key), credential: cred})
		}
	}
	if cred := yarnCredential(yarnAuth{NpmAuthToken: cmp.Or(tokenEnv, doc.NpmAuthToken), NpmAuthIdent: doc.NpmAuthIdent}); cred != nil {
		for _, registry := range registries {
			s.credentials = append(s.credentials, registryCredential{registry: registry, credential: cred})
		}
	}
	return s, nil
}

// An npmRegistries key is a URL or "//host/path".
func registryURL(key string) string {
	if strings.HasPrefix(key, "//") {
		return "https:" + key
	}
	return key
}

// nil when neither is set. An ident is a base64 "user:password", or that pair in the clear.
func yarnCredential(a yarnAuth) lazyCredential {
	switch {
	case a.NpmAuthToken != "":
		return bearer(a.NpmAuthToken)
	case a.NpmAuthIdent != "":
		return func() (string, error) {
			ident, err := expand(a.NpmAuthIdent)
			if strings.Contains(ident, ":") {
				ident = base64.StdEncoding.EncodeToString([]byte(ident))
			}
			return "Basic " + ident, err
		}
	}
	return nil
}

var yarnClassicLine = regexp.MustCompile(`^("[^"]*"|\S+)\s+(.+)$`)

// "key value" lines, either side optionally quoted.
func parseYarnClassicRc(data string) map[string]string {
	entries := map[string]string{}
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if m := yarnClassicLine.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "#") {
			entries[unquote(m[1])] = unquote(strings.TrimSpace(m[2]))
		}
	}
	return entries
}
