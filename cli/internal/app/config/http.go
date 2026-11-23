package config

import (
	"crypto/x509"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/spf13/afero"
)

// HTTP configures every outbound request (TLS, proxy) and the downloads of the built-in
// file steps (attempts, limits, the credentials of each server).
type HTTP struct {
	TLS      TLS               `mapstructure:"tls"`
	Proxy    Proxy             `mapstructure:"proxy"`
	Download Download          `mapstructure:"download"`
	Servers  map[string]Server `mapstructure:"servers"`
}

// TLS adds to how servers are trusted.
type TLS struct {
	// CAFile is a PEM bundle trusted besides the system's roots.
	CAFile             string `mapstructure:"ca_file"`
	InsecureSkipVerify bool   `mapstructure:"insecure_skip_verify"`
}

// Proxy, when URL is set, replaces the proxy the environment names.
type Proxy struct {
	URL      string   `mapstructure:"url"`
	Username string   `mapstructure:"username"`
	Password string   `mapstructure:"password"`
	NoProxy  []string `mapstructure:"no_proxy"`
}

// Download bounds each download: how often it is tried, how long it may stall, how much
// it may write.
type Download struct {
	MaxAttempts    int           `mapstructure:"max_attempts"`
	Backoff        time.Duration `mapstructure:"backoff"`
	MaxSize        Size          `mapstructure:"max_size"`
	ConnectTimeout time.Duration `mapstructure:"connect_timeout"`
	ReadTimeout    time.Duration `mapstructure:"read_timeout"`
}

// Server is the security of the requests whose URL starts with URL.
type Server struct {
	URL      string   `mapstructure:"url"`
	Security Security `mapstructure:"security"`
}

// Security is a server's credential; Type says which fields it reads.
type Security struct {
	Type     string `mapstructure:"type"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	Token    string `mapstructure:"token"`
	Header   string `mapstructure:"header"`
	Value    string `mapstructure:"value"`
	// Server is the id of the settings.xml <server> whose credentials a maven server sends.
	Server string `mapstructure:"server"`
}

// The security types of a server.
const (
	SecurityBasic      = "basic"
	SecurityBearer     = "bearer"
	SecurityHeader     = "header"
	SecurityRepository = "repository"
	SecurityNetrc      = "netrc"
	SecurityMaven      = "maven"
)

// Archive bounds what an archive may expand to.
type Archive struct {
	MaxExtractedSize Size `mapstructure:"max_extracted_size"`
	MaxEntries       int  `mapstructure:"max_entries"`
}

// validate never names a secret: a URL that holds credentials is refused without being quoted.
func (h HTTP) validate(fs afero.Fs, repository Repository) error {
	errs := []error{h.TLS.validate(fs), h.Proxy.validate()}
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

func (t TLS) validate(fs afero.Fs) error {
	if t.CAFile == "" {
		return nil
	}
	data, err := afero.ReadFile(fs, t.CAFile)
	if err != nil {
		return fmt.Errorf("http.tls.ca_file %q: %w", t.CAFile, err)
	}
	if !x509.NewCertPool().AppendCertsFromPEM(data) {
		return fmt.Errorf("http.tls.ca_file %q: holds no PEM certificate", t.CAFile)
	}
	return nil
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

// validate checks the shape only; whether the secrets are set is a credential (credentials).
func (s Security) validate(repository Repository) error {
	switch s.Type {
	case SecurityHeader:
		if s.Header == "" {
			return fmt.Errorf("security %s needs header", s.Type)
		}
	case SecurityRepository:
		if repository.Kind != KindGitLab && repository.Kind != KindGitHub {
			return fmt.Errorf("security %s needs a %s or %s repository", SecurityRepository, KindGitLab, KindGitHub)
		}
	case SecurityMaven:
		if s.Server == "" {
			return fmt.Errorf("security %s needs server: the id of a <server> in settings.xml", s.Type)
		}
	case SecurityBasic, SecurityBearer, SecurityNetrc:
	default:
		return fmt.Errorf("security type %q is not %s, %s, %s, %s, %s or %s", s.Type, SecurityBasic, SecurityBearer, SecurityHeader, SecurityRepository, SecurityNetrc, SecurityMaven)
	}
	return nil
}

// credentials requires the secrets the type sends. Netrc's are read from its file when the
// toolkit is built, and repository's is the repository's token.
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

// checkURL refuses raw, the value of key, unless it is absolute and of one of schemes. It
// quotes raw only when raw holds no credentials, which are refused with advice.
func checkURL(key, raw, advice string, schemes ...string) error {
	want := strings.Join(schemes[:len(schemes)-1], ", ") + " or " + schemes[len(schemes)-1]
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
