package config

import (
	"cmp"
	"slices"
	"strings"
)

// minSecretLength keeps short values unmasked: masking every "admin" or "1234" in a message
// would hide more than it protects.
const minSecretLength = 6

// SecretMask replaces the configuration's credentials and the strings of its plugin settings in a
// text with "***". Its zero value masks nothing.
type SecretMask struct {
	replacer *strings.Replacer
}

func NewSecretMask(cfg Configuration) SecretMask {
	secrets := []string{cfg.Repository.Token, cfg.HTTP.Proxy.Password}
	for _, e := range cfg.Engines {
		secrets = append(secrets, e.Token)
	}
	for _, s := range cfg.HTTP.Servers {
		secrets = append(secrets, s.Security.Password, s.Security.Token, s.Security.Value)
	}
	for _, p := range cfg.Plugins {
		secrets = appendStrings(secrets, p.Settings)
	}
	secrets = slices.DeleteFunc(secrets, func(s string) bool { return len(s) < minSecretLength })
	if len(secrets) == 0 {
		return SecretMask{}
	}
	// strings.Replacer tries its pairs in order at each position, so a secret that holds
	// another is tried first and masked whole.
	slices.SortFunc(secrets, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b)) })
	pairs := make([]string, 0, 2*len(secrets))
	for _, s := range slices.Compact(secrets) {
		pairs = append(pairs, s, "***")
	}
	return SecretMask{replacer: strings.NewReplacer(pairs...)}
}

func appendStrings(to []string, value any) []string {
	switch v := value.(type) {
	case string:
		to = append(to, v)
	case map[string]any:
		for _, e := range v {
			to = appendStrings(to, e)
		}
	case []any:
		for _, e := range v {
			to = appendStrings(to, e)
		}
	}
	return to
}

func (m SecretMask) Mask(text string) string {
	if m.replacer == nil {
		return text
	}
	return m.replacer.Replace(text)
}

// MaskError returns err itself when it holds no secret; the masked error still wraps err,
// so errors.Is and errors.As hold.
func (m SecretMask) MaskError(err error) error {
	if err == nil {
		return nil
	}
	text := m.Mask(err.Error())
	if text == err.Error() {
		return err
	}
	return &maskedError{text: text, err: err}
}

type maskedError struct {
	text string
	err  error
}

func (e *maskedError) Error() string { return e.text }

func (e *maskedError) Unwrap() error { return e.err }
