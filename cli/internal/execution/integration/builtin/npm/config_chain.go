package npm

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

const publicRegistry = "https://registry.npmjs.org/"

var envVar = regexp.MustCompile(`\$\{([^}]*)\}`)

// Built when it is used, so a ${VAR} is read, and an incomplete credential refused, only then.
type lazyCredential func() (string, error)

// Of the registry at a host prefix ("//host/path/") or a URL, for the packages of scope or, with no
// scope, for any. The registry keeps its ${VAR} until the credential is looked up.
type registryCredential struct {
	scope      string
	registry   string
	credential lazyCredential
}

func (r registryCredential) hostPrefix() (string, error) {
	registry, err := expand(r.registry)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(registry, "//") {
		return registry, nil
	}
	return r.hostPrefixOf(registry)
}

// What one configuration file, with its environment variables, says. Values keep their ${VAR} until
// they are used.
type configSource struct {
	name            string
	defaultRegistry string
	registryByScope map[string]string
	credentials     []registryCredential
}

func newSource(name string) configSource {
	return configSource{name: name, registryByScope: map[string]string{}}
}

// In the client's order: for each registry and each credential, the first source that sets it wins.
type configChain struct {
	sources []configSource
	log     *zap.Logger
}

// The scope's registry, else the default one, else the public registry.
func (c configChain) registry(scope string) (string, error) {
	if scope != "" {
		for _, s := range c.sources {
			if v, ok := s.registryByScope[scope]; ok {
				return c.registryOf(s, scope, v)
			}
		}
	}
	for _, s := range c.sources {
		if s.defaultRegistry != "" {
			return c.registryOf(s, "", s.defaultRegistry)
		}
	}
	return publicRegistry, nil
}

func (c configChain) registryOf(s configSource, scope, raw string) (string, error) {
	v, err := expand(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", s.name, err)
	}
	c.log.Debug("npm registry", zap.String("file", s.name), zap.String("scope", scope), zap.String("registry", workspace.RedactURL(v)))
	return v, nil
}

// The scope's credential for rawURL's registry, else the registry's with the longest path holding
// rawURL; "" when none match. Of equal ones the first source wins.
func (c configChain) authorization(scope, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err //nolint:wrapcheck // Registry.Resolve adds the npm prefix
	}
	target := "//" + u.Host + "/"
	if path := strings.Trim(u.Path, "/"); path != "" {
		target += path + "/"
	}
	var m credentialMatch
	found := false
	for _, s := range []string{scope, ""} {
		if m, found = c.longestPrefixCredential(s, target); found || scope == "" {
			break
		}
	}
	if !found {
		return "", nil
	}
	v, err := m.cred()
	if err != nil {
		return "", fmt.Errorf("%s: %w", m.name, err)
	}
	c.log.Debug("npm credential", zap.String("file", m.name), zap.String("prefix", m.prefix))
	return v, nil
}

type credentialMatch struct {
	name, prefix string
	cred         lazyCredential
}

func (c configChain) longestPrefixCredential(scope, target string) (best credentialMatch, found bool) {
	for _, s := range c.sources {
		for _, rc := range s.credentials {
			p, err := rc.hostPrefix()
			if rc.scope != scope || err != nil || !strings.HasPrefix(target, p) {
				continue
			}
			if !found || len(p) > len(best.prefix) {
				best, found = credentialMatch{name: s.name, prefix: p, cred: rc.credential}, true
			}
		}
	}
	return best, found
}

// A host prefix is "//host/path/".
func (r registryCredential) hostPrefixOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("registry %q: %w", rawURL, err)
	}
	return "//" + u.Host + "/" + strings.TrimPrefix(strings.TrimSuffix(u.Path, "/")+"/", "/"), nil
}

func bearer(raw string) lazyCredential {
	return func() (string, error) {
		token, err := expand(raw)
		return "Bearer " + token, err
	}
}

func basic(raw string) lazyCredential {
	return func() (string, error) {
		auth, err := expand(raw)
		return "Basic " + auth, err
	}
}

// Replaces each ${NAME} by the environment's; every unset one is an error.
func expand(v string) (string, error) {
	var missing error
	out := envVar.ReplaceAllStringFunc(v, func(m string) string {
		name := m[2 : len(m)-1]
		val, ok := os.LookupEnv(name)
		if !ok {
			missing = errors.Join(missing, fmt.Errorf("${%s} is not set", name))
		}
		return val
	})
	return out, missing
}
