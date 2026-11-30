package config

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

// Replaces the configuration's credentials, and the secrets added since, with "***". Safe for concurrent use:
// Mask takes no lock and Add swaps in a new replacer, so a text masked before an Add is not masked again.
// The zero value masks nothing until a secret is added; it must not be copied.
type SecretMask struct {
	mu       sync.Mutex
	secrets  []string
	replacer atomic.Pointer[strings.Replacer]
}

func NewSecretMask(cfg Configuration) *SecretMask {
	secrets := []string{cfg.Repository.Token, cfg.HTTP.Proxy.Password}
	for _, e := range cfg.Engines {
		secrets = append(secrets, e.Token)
	}
	for _, s := range cfg.HTTP.Servers {
		secrets = append(secrets, s.Security.Password, s.Security.Token, s.Security.Value)
	}
	m := &SecretMask{}
	m.Add(secrets...)
	return m
}

// Leaves out an empty secret, as NewSecretMask does: it would match between every two characters.
func (m *SecretMask) Add(secrets ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := len(m.secrets)
	for _, s := range secrets {
		if s != "" && !slices.Contains(m.secrets, s) {
			m.secrets = append(m.secrets, s)
		}
	}
	if len(m.secrets) == n {
		return
	}
	// strings.Replacer tries its pairs in order at each position, so a secret that holds
	// another is tried first and masked whole.
	slices.SortFunc(m.secrets, func(a, b string) int { return cmp.Or(cmp.Compare(len(b), len(a)), strings.Compare(a, b)) })
	pairs := make([]string, 0, 2*len(m.secrets))
	for _, s := range m.secrets {
		pairs = append(pairs, s, "***")
	}
	m.replacer.Store(strings.NewReplacer(pairs...))
}

func (m *SecretMask) Mask(text string) string {
	replacer := m.replacer.Load()
	if replacer == nil {
		return text
	}
	return replacer.Replace(text)
}

// Returns err itself when it holds no secret; the masked error still wraps err,
// so errors.Is and errors.As hold. A mismatch's expected and actual values are masked
// too: errors.As finds the masked mismatch before err's own.
func (m *SecretMask) MaskError(err error) error {
	if err == nil {
		return nil
	}
	text := m.Mask(err.Error())
	if mismatch, ok := errors.AsType[*step.MismatchError](err); ok {
		expected, actual := m.Mask(mismatch.Expected), m.Mask(mismatch.Actual)
		if expected != mismatch.Expected || actual != mismatch.Actual {
			err = &step.MismatchError{Expected: expected, Actual: actual, Err: err}
		}
	}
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
