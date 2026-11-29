package npm

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

const defaultRegistry = "https://registry.npmjs.org/"

var envVar = regexp.MustCompile(`\$\{([^}]*)\}`)

// credential is the Authorization header value of a host prefix, built when it is used so
// that a ${VAR} is read, and an incomplete credential refused, only then.
type credential func() (string, error)

// registryCredential is the credential of the registry at a host prefix ("//host/path/")
// or at a URL, for the packages of scope or, with no scope, for any. The registry keeps
// its ${VAR} until the credential is looked up.
type registryCredential struct {
	scope    string
	registry string
	cred     credential
}

// prefix is the host prefix of the registry, which a ${VAR} that is not set cannot name.
func (r registryCredential) prefix() (string, error) {
	registry, err := expand(r.registry)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(registry, "//") {
		return registry, nil
	}
	return r.prefixOf(registry)
}

// source is what one configuration file, with its environment variables, says: the
// registry of each scope and the default one, and the credentials of the registries.
// Values keep their ${VAR} until they are used.
type source struct {
	name        string
	registry    string
	scopes      map[string]string
	credentials []registryCredential
}

func newSource(name string) source {
	return source{name: name, scopes: map[string]string{}}
}

// chain is the sources of a client in order. For each scope's registry, the default one
// and each host's credential, the first source that sets it wins.
type chain struct {
	sources []source
	log     *zap.Logger
}

// registry is where a package of scope ("" for none) is: the scope's, else the default
// one, else the public registry.
func (c chain) registry(scope string) (string, error) {
	if scope != "" {
		for _, s := range c.sources {
			if v, ok := s.scopes[scope]; ok {
				return c.registryOf(s, scope, v)
			}
		}
	}
	for _, s := range c.sources {
		if s.registry != "" {
			return c.registryOf(s, "", s.registry)
		}
	}
	return defaultRegistry, nil
}

func (c chain) registryOf(s source, scope, raw string) (string, error) {
	v, err := expand(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", s.name, err)
	}
	c.log.Debug("npm registry", zap.String("file", s.name), zap.String("scope", scope), zap.String("registry", workspace.RedactURL(v)))
	return v, nil
}

// authorization is the Authorization header value for a request of a package of scope
// ("" for none) to rawURL: the credential of the scope for the registry rawURL is in, else
// the credential of the registry, the longest path that holds rawURL; "" when none match.
// Of equal ones the first source wins.
func (c chain) authorization(scope, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err //nolint:wrapcheck // Registry.Resolve adds the npm prefix
	}
	target := "//" + u.Host + "/"
	if path := strings.Trim(u.Path, "/"); path != "" {
		target += path + "/"
	}
	var m match
	found := false
	for _, s := range []string{scope, ""} {
		if m, found = c.credentialOf(s, target); found || scope == "" {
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

// match is the credential found for a registry, and the file and host prefix it comes from.
type match struct {
	name, prefix string
	cred         credential
}

// credentialOf is the credential of scope for the registry whose host prefix holds target
// and is the longest.
func (c chain) credentialOf(scope, target string) (best match, found bool) {
	for _, s := range c.sources {
		for _, rc := range s.credentials {
			p, err := rc.prefix()
			if rc.scope != scope || err != nil || !strings.HasPrefix(target, p) {
				continue
			}
			if !found || len(p) > len(best.prefix) {
				best, found = match{name: s.name, prefix: p, cred: rc.cred}, true
			}
		}
	}
	return best, found
}

// prefixOf is the host prefix, "//host/path/", of a registry's URL.
func (r registryCredential) prefixOf(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("registry %q: %w", rawURL, err)
	}
	return "//" + u.Host + "/" + strings.TrimPrefix(strings.TrimSuffix(u.Path, "/")+"/", "/"), nil
}

func bearer(raw string) credential {
	return func() (string, error) {
		token, err := expand(raw)
		return "Bearer " + token, err
	}
}

func basic(raw string) credential {
	return func() (string, error) {
		auth, err := expand(raw)
		return "Basic " + auth, err
	}
}

// expand replaces each ${NAME} by the environment's; every unset one is an error.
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
