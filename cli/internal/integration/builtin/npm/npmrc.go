package npm

import (
	"encoding/base64"
	"fmt"
	"strings"
)

// parseNpmrc is the key=value lines of an .npmrc, which pnpm's rc and Yarn's classic
// .npmrc reads share.
func parseNpmrc(data string) map[string]string {
	entries := map[string]string{}
	for line := range strings.SplitSeq(data, "\n") {
		line = strings.TrimSpace(line)
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		entries[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
	}
	return entries
}

func unquote(v string) string {
	if n := len(v); n >= 2 && (v[0] == '"' || v[0] == '\'') && v[n-1] == v[0] {
		return v[1 : n-1]
	}
	return v
}

// entriesSource is the source of the entries of an npm-style file (.npmrc, pnpm's rc,
// Yarn's classic .yarnrc): registry, @scope:registry and //host/path/:_authToken, :_auth
// or :username with :_password. registryEnv, when set, is the default registry over the
// file's, never over a scope's.
func entriesSource(name string, entries map[string]string, registryEnv string) source {
	s := newSource(name)
	s.registry = entries["registry"]
	if registryEnv != "" {
		s.registry = registryEnv
	}
	seen := map[string]bool{}
	for key, v := range entries {
		i := strings.LastIndex(key, ":")
		switch {
		case i < 0:
		case strings.HasPrefix(key, "@") && key[i+1:] == "registry":
			s.scopes[key[:i]] = v
		case strings.HasPrefix(key, "//"):
			if c := npmrcCredential(entries, key[:i]); c != nil && !seen[key[:i]] {
				seen[key[:i]] = true
				s.credentials = append(s.credentials, registryCredential{registry: key[:i], cred: c})
			}
		}
	}
	return s
}

// npmrcCredential is the credential the entries of prefix hold: _authToken, else _auth,
// else username with _password; nil when it has none.
func npmrcCredential(entries map[string]string, prefix string) credential {
	if v, ok := entries[prefix+":_authToken"]; ok {
		return bearer(v)
	}
	if v, ok := entries[prefix+":_auth"]; ok {
		return basic(v)
	}
	user, ok := entries[prefix+":username"]
	if !ok {
		return nil
	}
	return func() (string, error) {
		encoded, ok := entries[prefix+":_password"]
		if !ok {
			return "", fmt.Errorf("%s:username has no %s:_password", prefix, prefix)
		}
		user, err := expand(user)
		if err != nil {
			return "", err
		}
		if encoded, err = expand(encoded); err != nil {
			return "", err
		}
		password, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return "", fmt.Errorf("%s:_password is not base64", prefix)
		}
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+string(password))), nil
	}
}
