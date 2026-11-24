package config

import (
	"crypto/x509"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

type HTTP struct {
	TLS      TLS               `mapstructure:"tls"`
	Proxy    Proxy             `mapstructure:"proxy"`
	Download Download          `mapstructure:"download"`
	Servers  map[string]Server `mapstructure:"servers"`
}

type TLS struct {
	CAFile             string `mapstructure:"ca_file"`
	InsecureSkipVerify bool   `mapstructure:"insecure_skip_verify"`
}

type Proxy struct {
	URL      string   `mapstructure:"url"`
	Username string   `mapstructure:"username"`
	Password string   `mapstructure:"password"`
	NoProxy  []string `mapstructure:"no_proxy"`
}

type Download struct {
	MaxAttempts    int           `mapstructure:"max_attempts"`
	Backoff        time.Duration `mapstructure:"backoff"`
	MaxSize        Size          `mapstructure:"max_size"`
	ConnectTimeout time.Duration `mapstructure:"connect_timeout"`
	ReadTimeout    time.Duration `mapstructure:"read_timeout"`
}

type Server struct {
	URL      string   `mapstructure:"url"`
	Security Security `mapstructure:"security"`
}

type Security struct {
	Type     string `mapstructure:"type"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	Token    string `mapstructure:"token"`
	Header   string `mapstructure:"header"`
	Value    string `mapstructure:"value"`
	Server   string `mapstructure:"server"`
}

const (
	SecurityBasic      = "basic"
	SecurityBearer     = "bearer"
	SecurityHeader     = "header"
	SecurityRepository = "repository"
	SecurityNetrc      = "netrc"
	SecurityMaven      = "maven"
)

type Archive struct {
	MaxExtractedSize  Size `mapstructure:"max_extracted_size"`
	MaxEntries        int  `mapstructure:"max_entries"`
	MaxSavedEntrySize Size `mapstructure:"max_saved_entry_size"`
}

func (a Archive) validate() error {
	if a.MaxSavedEntrySize <= 0 {
		return fmt.Errorf("archive.max_saved_entry_size %d: must be positive", a.MaxSavedEntrySize)
	}
	return nil
}

// validate never names a secret: a URL that holds credentials is refused without being quoted.
func (h HTTP) validate(repository Repository) error {
	errs := []error{h.TLS.validate(), h.Proxy.validate()}
	if h.Download.MaxAttempts < 1 {
		errs = append(errs, fmt.Errorf("http.download.max_attempts %d: at least 1", h.Download.MaxAttempts))
	}
	for _, name := range slices.Sorted(maps.Keys(h.Servers)) {
		if err := h.Servers[name].validate(repository); err != nil {
			errs = append(errs, fmt.Errorf("http.servers %q: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

func (t TLS) validate() error {
	if t.CAFile == "" {
		return nil
	}
	ok, err := t.AppendCA(x509.NewCertPool())
	switch {
	case err != nil:
		return fmt.Errorf("http.tls.ca_file %q: %w", t.CAFile, err)
	case !ok:
		return fmt.Errorf("http.tls.ca_file %q: holds no PEM certificate", t.CAFile)
	}
	return nil
}

// AppendCA adds the certificates of CAFile to pool, and reports whether the file held any.
func (t TLS) AppendCA(pool *x509.CertPool) (bool, error) {
	data, err := os.ReadFile(t.CAFile)
	if err != nil {
		return false, err //nolint:wrapcheck // the caller names the key
	}
	return pool.AppendCertsFromPEM(data), nil
}

func (p Proxy) validate() error {
	if p.URL == "" {
		if p.Username != "" || p.Password != "" || len(p.NoProxy) > 0 {
			return errors.New("http.proxy: username, password and no_proxy need http.proxy.url")
		}
		return nil
	}
	return checkURL("http.proxy.url", p.URL, "set http.proxy.username and http.proxy.password", "http", "https", "socks5")
}

func (s Server) validate(repository Repository) error {
	return errors.Join(checkURL("url", s.URL, "set them under security", "http", "https"), s.Security.validate(repository))
}

func (s Security) validate(repository Repository) error {
	switch s.Type {
	case SecurityHeader:
		if s.Header == "" {
			return fmt.Errorf("security %s needs header", s.Type)
		}
	case SecurityRepository:
		if !repository.isGit() {
			return fmt.Errorf("security %s needs a %s or %s repository", SecurityRepository, KindGitLab, KindGitHub)
		}
	case SecurityMaven:
		if s.Server == "" {
			return fmt.Errorf("security %s needs server: the id of a <server> in settings.xml", s.Type)
		}
	case SecurityBasic, SecurityBearer, SecurityNetrc:
	default:
		return oneOf("security type", s.Type, SecurityBasic, SecurityBearer, SecurityHeader, SecurityRepository, SecurityNetrc, SecurityMaven)
	}
	return nil
}

// Netrc's secrets are read from its file when the toolkit is built, and the repository's is the repository's token.
func (s Security) credentials() error {
	var missing []string
	need := func(field, value string) {
		if value == "" {
			missing = append(missing, field)
		}
	}
	switch s.Type {
	case SecurityBasic:
		need("username", s.Username)
		need("password", s.Password)
	case SecurityBearer:
		need("token", s.Token)
	case SecurityHeader:
		need("value", s.Value)
	}
	if len(missing) > 0 {
		return fmt.Errorf("security %s needs %s", s.Type, strings.Join(missing, ", "))
	}
	return nil
}

// checkURL quotes raw only when it holds no credentials, which are refused with advice.
func checkURL(key, raw, advice string, schemes ...string) error {
	want := joinOr(schemes)
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return fmt.Errorf("%s: not an absolute %s URL", key, want)
	case u.User != nil:
		return fmt.Errorf("%s: holds credentials: %s", key, advice)
	case !slices.Contains(schemes, u.Scheme) || u.Host == "":
		return fmt.Errorf("%s %q: not an absolute %s URL", key, raw, want)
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
