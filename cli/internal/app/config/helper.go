package config

import (
	"fmt"
	"net/url"
	"strings"
)

// checkNoCredentials never quotes raw, which may hold a secret: the configuration loads
// before any mask exists. It checks neither the scheme nor the host.
func checkNoCredentials(key, raw, advice string) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return fmt.Errorf("%s: not a URL", key)
	case u.User != nil:
		return fmt.Errorf("%s: holds credentials: %s", key, advice)
	default:
		return nil
	}
}

func joinOr(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	return strings.Join(values[:len(values)-1], ", ") + " or " + values[len(values)-1]
}

// oneOf names what a field may hold, and does not repeat in its message a list kept in its check.
func oneOf(subject, value string, allowed ...string) error {
	return fmt.Errorf("%s %q is not %s", subject, value, joinOr(allowed))
}
