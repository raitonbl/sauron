package npm

import (
	"encoding/base64"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// yarnAuth is the credential a Yarn Berry configuration gives a registry.
type yarnAuth struct {
	NpmAuthToken string `yaml:"npmAuthToken"`
	NpmAuthIdent string `yaml:"npmAuthIdent"`
}

// yarnrcYML is the part of a Yarn Berry .yarnrc.yml that names registries.
type yarnrcYML struct {
	yarnAuth      `yaml:",inline"`
	NpmRegistries map[string]yarnAuth `yaml:"npmRegistries"`
	NpmScopes     map[string]struct {
		yarnAuth          `yaml:",inline"`
		NpmRegistryServer string `yaml:"npmRegistryServer"`
	} `yaml:"npmScopes"`
	NpmRegistryServer string `yaml:"npmRegistryServer"`
}

// parseYarnrcYML is the source of a Berry file. registryEnv and tokenEnv are
// $YARN_NPM_REGISTRY_SERVER and $YARN_NPM_AUTH_TOKEN, which beat the file's top-level
// keys.
//
// A package takes the credential of its scope, else of its registry, else the top-level
// one, which reaches every registry the file names. Maps are read in key order, so what
// two keys give one registry is the same in every run.
func parseYarnrcYML(name string, data []byte, registryEnv, tokenEnv string) (source, error) {
	var doc yarnrcYML
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return source{}, fmt.Errorf("yarnrc %q: %w", name, err)
	}
	s := newSource(name)
	s.registry = first(registryEnv, doc.NpmRegistryServer)
	fallback := first(s.registry, defaultRegistry)
	registries := []string{fallback}
	for _, scope := range slices.Sorted(maps.Keys(doc.NpmScopes)) {
		sc := doc.NpmScopes[scope]
		if sc.NpmRegistryServer != "" {
			s.scopes["@"+scope] = sc.NpmRegistryServer
			registries = append(registries, sc.NpmRegistryServer)
		}
		if cred := yarnCredential(sc.yarnAuth); cred != nil {
			s.credentials = append(s.credentials, registryCredential{scope: "@" + scope, registry: first(sc.NpmRegistryServer, fallback), cred: cred})
		}
	}
	for _, key := range slices.Sorted(maps.Keys(doc.NpmRegistries)) {
		if cred := yarnCredential(doc.NpmRegistries[key]); cred != nil {
			s.credentials = append(s.credentials, registryCredential{registry: registryURL(key), cred: cred})
		}
	}
	if cred := yarnCredential(yarnAuth{NpmAuthToken: first(tokenEnv, doc.NpmAuthToken), NpmAuthIdent: doc.NpmAuthIdent}); cred != nil {
		for _, registry := range registries {
			s.credentials = append(s.credentials, registryCredential{registry: registry, cred: cred})
		}
	}
	return s, nil
}

// registryURL is the URL of an npmRegistries key, which is a URL or "//host/path".
func registryURL(key string) string {
	if strings.HasPrefix(key, "//") {
		return "https:" + key
	}
	return key
}

// yarnCredential is the token, else the ident, as a header value; nil when neither is set.
// An ident is a base64 "user:password", or that pair in the clear.
func yarnCredential(a yarnAuth) credential {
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

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

var classicLine = regexp.MustCompile(`^("[^"]*"|\S+)\s+(.+)$`)

// parseYarnrc is the entries of a Yarn classic .yarnrc: "key value" lines, either side
// optionally quoted.
func parseYarnrc(data string) map[string]string {
	entries := map[string]string{}
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		if m := classicLine.FindStringSubmatch(line); m != nil && !strings.HasPrefix(line, "#") {
			entries[unquote(m[1])] = unquote(strings.TrimSpace(m[2]))
		}
	}
	return entries
}
