// Package npm resolves an npm coordinate, name@version, to the tarball its registry
// serves and the integrity it must have. The registry and its credentials are those of
// an http.servers entry, or else the host's ~/.npmrc.
package npm

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/spf13/afero"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// maxPackument bounds a packument read: the abbreviated form of the biggest packages is
// a few MiB.
const maxPackument = 64 << 20

var (
	errCoordinate = errors.New("npm: coordinate")
	errPackument  = errors.New("npm: packument")

	nameRe = regexp.MustCompile(`^(@[A-Za-z0-9._~-]+/)?[A-Za-z0-9][A-Za-z0-9._~-]*$`)
	// semverRe is semver 2.0.0; a dist-tag or a range is not one.
	semverRe = regexp.MustCompile(`^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)` +
		`(-((0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*)(\.(0|[1-9]\d*|\d*[A-Za-z-][0-9A-Za-z-]*))*))?` +
		`(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
)

// downloader is builtin/http: a GET that adds the credentials of the http.servers entry
// that matches, else the authorization it is given, and wraps service.ErrNotFound for a 404.
type downloader interface {
	DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error
}

// Registry resolves npm coordinates against one registry configuration.
type Registry struct {
	rc     npmrc
	server string
	dl     downloader
}

// New reads ~/.npmrc through fs once, unless cfg names an http.servers entry.
func New(cfg config.Registry, servers map[string]config.Server, dl downloader, fs afero.Fs) (*Registry, error) {
	r := &Registry{dl: dl}
	if cfg.Server != "" {
		s, ok := servers[cfg.Server]
		if !ok {
			return nil, fmt.Errorf("npm: server %q: not a server of http.servers", cfg.Server)
		}
		r.server = s.URL
		return r, nil
	}
	rc, err := readNpmrc(fs)
	if err != nil {
		return nil, err
	}
	r.rc = rc
	return r, nil
}

// Resolve is the tarball of name@version. A package or version the registry does not
// have wraps service.ErrNotFound.
func (r *Registry) Resolve(ctx context.Context, coordinate string) (service.Resolved, error) {
	name, version, err := parseCoordinate(coordinate)
	if err != nil {
		return service.Resolved{}, err
	}
	base := r.server
	if base == "" {
		scope, _, _ := strings.Cut(name, "/")
		if !strings.HasPrefix(scope, "@") {
			scope = ""
		}
		if base, err = r.rc.registry(scope); err != nil {
			return service.Resolved{}, err
		}
	}
	body, err := r.packument(ctx, strings.TrimSuffix(base, "/")+"/"+url.PathEscape(name))
	if err != nil {
		return service.Resolved{}, fmt.Errorf("npm: %s: %w", coordinate, err)
	}
	var doc struct {
		Versions map[string]struct {
			Dist dist `json:"dist"`
		} `json:"versions"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return service.Resolved{}, fmt.Errorf("%w of %s: %w", errPackument, coordinate, err)
	}
	v, ok := doc.Versions[version]
	if !ok {
		return service.Resolved{}, fmt.Errorf("npm: %s: no such version: %w", coordinate, service.ErrNotFound)
	}
	if v.Dist.Tarball == "" {
		return service.Resolved{}, fmt.Errorf("%w of %s: version has no dist.tarball", errPackument, coordinate)
	}
	auth, err := r.authorization(v.Dist.Tarball)
	if err != nil {
		return service.Resolved{}, err
	}
	return service.Resolved{URL: v.Dist.Tarball, Name: path.Base(v.Dist.Tarball), Authorization: auth, Verify: v.Dist.verify()}, nil
}

// authorization is the header value the tarball at rawURL needs from ~/.npmrc; "" for a
// registry that is an http.servers entry, whose credentials the downloader applies, and
// when none match.
func (r *Registry) authorization(rawURL string) (string, error) {
	if r.server != "" {
		return "", nil
	}
	return r.rc.authorization(rawURL)
}

// packument reads the packument at u: with the credentials of the http.servers entry that
// matches, else of ~/.npmrc.
func (r *Registry) packument(ctx context.Context, u string) ([]byte, error) {
	auth, err := r.authorization(u)
	if err != nil {
		return nil, err
	}
	accept := service.Header{Name: "Accept", Value: "application/vnd.npm.install-v1+json"}
	var buf limitedBuffer
	if err := r.dl.DownloadAuthorized(ctx, u, auth, []service.Header{accept}, &buf); err != nil {
		return nil, fmt.Errorf("get packument: %w", err)
	}
	return buf.b, nil
}

// limitedBuffer collects a packument, failing past maxPackument.
type limitedBuffer struct {
	b []byte
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if len(l.b)+len(p) > maxPackument {
		return 0, fmt.Errorf("%w: larger than %d bytes", errPackument, maxPackument)
	}
	l.b = append(l.b, p...)
	return len(p), nil
}

// parseCoordinate splits name@version on the last @, and requires a semver version.
func parseCoordinate(coordinate string) (name, version string, err error) {
	i := strings.LastIndex(coordinate, "@")
	if i <= 0 {
		return "", "", fmt.Errorf("%w %q: expected name@version or @scope/name@version", errCoordinate, coordinate)
	}
	name, version = coordinate[:i], coordinate[i+1:]
	if !nameRe.MatchString(name) || !semverRe.MatchString(version) {
		return "", "", fmt.Errorf("%w %q: expected name@version with a semver version, never a tag or a range", errCoordinate, coordinate)
	}
	return name, version, nil
}

// dist is the part of a version that says where its tarball is and what it must hold.
type dist struct {
	Tarball   string `json:"tarball"`
	Integrity string `json:"integrity"`
	Shasum    string `json:"shasum"`
}

// sriHashes are the Subresource Integrity algorithms read, strongest first.
var sriHashes = []struct {
	name string
	new  func() hash.Hash
}{
	{"sha512", sha512.New},
	{"sha256", sha256.New},
	{"sha1", sha1.New},
}

// verify is the integrity check of the tarball: the strongest entry of dist.integrity,
// else dist.shasum (SHA-1), else none.
func (d dist) verify() func() (hash.Hash, []byte) {
	entries := strings.Fields(d.Integrity)
	for _, alg := range sriHashes {
		for _, e := range entries {
			prefix, digest, ok := strings.Cut(e, "-")
			if !ok || prefix != alg.name {
				continue
			}
			digest, _, _ = strings.Cut(digest, "?")
			if want, err := base64.StdEncoding.DecodeString(digest); err == nil {
				return func() (hash.Hash, []byte) { return alg.new(), want }
			}
		}
	}
	if want, err := hex.DecodeString(d.Shasum); err == nil && len(want) > 0 {
		return func() (hash.Hash, []byte) { return sha1.New(), want }
	}
	return nil
}
