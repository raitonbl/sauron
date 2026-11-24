package workspace

import (
	"errors"
	"net/url"
)

// Redact drops the user and the query of the URL in err's *url.Error, which net/http writes
// whole in its message: a signed URL carries its signature in the query. A wrapping error
// keeps the message it was made with, so Redact goes before any wrapping.
func Redact(err error) error {
	if ue, ok := errors.AsType[*url.Error](err); ok {
		ue.URL = RedactURL(ue.URL)
	}
	return err
}

// RedactURL is rawURL without its user, query and fragment; text that does not parse is
// replaced, never quoted.
func RedactURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "<invalid URL>"
	}
	u.User, u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = nil, "", false, "", ""
	return u.String()
}
