package npm

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/afero"
)

const defaultRegistry = "https://registry.npmjs.org/"

var envVar = regexp.MustCompile(`\$\{([^}]*)\}`)

// npmrc is the user's npm configuration, $NPM_CONFIG_USERCONFIG or else ~/.npmrc: its
// key=value lines, with ${ENV} left to expand when a value is used.
type npmrc struct {
	entries map[string]string
}

// readNpmrc reads the file through fs; a missing file is an empty configuration.
func readNpmrc(fs afero.Fs) (npmrc, error) {
	p := os.Getenv("NPM_CONFIG_USERCONFIG")
	if p == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return npmrc{}, fmt.Errorf("npmrc: %w", err)
		}
		p = filepath.Join(home, ".npmrc")
	}
	data, err := afero.ReadFile(fs, p)
	if errors.Is(err, os.ErrNotExist) {
		return npmrc{}, nil
	}
	if err != nil {
		return npmrc{}, fmt.Errorf("npmrc %q: %w", p, err)
	}
	return parseNpmrc(string(data)), nil
}

func parseNpmrc(data string) npmrc {
	rc := npmrc{entries: map[string]string{}}
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}
		rc.entries[strings.TrimSpace(key)] = value
	}
	return rc
}

// registry is where a package of scope ("" for none) is: the scope's, else
// $NPM_CONFIG_REGISTRY, else the file's, else the public registry.
func (rc npmrc) registry(scope string) (string, error) {
	if scope != "" {
		if v, ok := rc.entries[scope+":registry"]; ok {
			return expand(v)
		}
	}
	if v := os.Getenv("NPM_CONFIG_REGISTRY"); v != "" {
		return v, nil
	}
	if v, ok := rc.entries["registry"]; ok {
		return expand(v)
	}
	return defaultRegistry, nil
}

// authorization is the Authorization header value the credentials of rawURL's host give,
// from the most specific path to the host; "" when none match.
func (rc npmrc) authorization(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("npmrc: %w", err)
	}
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := len(segments); i >= 0; i-- {
		prefix := "//" + u.Host + "/"
		if i > 0 {
			prefix += strings.Join(segments[:i], "/") + "/"
		}
		if v, err := rc.credential(prefix); v != "" || err != nil {
			return v, err
		}
	}
	return "", nil
}

func (rc npmrc) credential(prefix string) (string, error) {
	if v, ok := rc.entries[prefix+":_authToken"]; ok {
		token, err := expand(v)
		return "Bearer " + token, err
	}
	if v, ok := rc.entries[prefix+":_auth"]; ok {
		auth, err := expand(v)
		return "Basic " + auth, err
	}
	user, ok := rc.entries[prefix+":username"]
	if !ok {
		return "", nil
	}
	encoded, ok := rc.entries[prefix+":_password"]
	if !ok {
		return "", fmt.Errorf("npmrc: %s:username has no %s:_password", prefix, prefix)
	}
	user, err := expand(user)
	if err != nil {
		return "", err
	}
	encoded, err = expand(encoded)
	if err != nil {
		return "", err
	}
	password, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", fmt.Errorf("npmrc: %s:_password is not base64", prefix)
	}
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+string(password))), nil
}

// expand replaces each ${NAME} by the environment's; an unset one is an error.
func expand(v string) (string, error) {
	var missing error
	out := envVar.ReplaceAllStringFunc(v, func(m string) string {
		name := m[2 : len(m)-1]
		val, ok := os.LookupEnv(name)
		if !ok {
			missing = fmt.Errorf("npmrc: ${%s} is not set", name)
		}
		return val
	})
	return out, missing
}
