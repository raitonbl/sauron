// Package npm resolves an npm coordinate, name@version, to the tarball its registry serves.
package npm

import (
	"bytes"
	"context"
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

	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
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

type Registry struct {
	files  chain
	server string
	dl     downloader
}

// New reads the files of cfg.Client once, unless cfg names an http.servers entry. A
// missing file is read as empty.
func New(cfg config.NpmRegistry, servers map[string]config.Server, dl downloader, log *zap.Logger, npmrc, pnpmrc, yarnrc, yarnrcYML string) (*Registry, error) {
	r := &Registry{dl: dl}
	if cfg.Server != "" {
		r.server = servers[cfg.Server].URL
		return r, nil
	}
	files, err := readChain(cfg.Client, hostPaths{npmrc: npmrc, pnpmrc: pnpmrc, yarnrc: yarnrc, yarnrcYML: yarnrcYML}, log)
	if err != nil {
		return nil, fmt.Errorf("npm: %w", err)
	}
	r.files = files
	return r, nil
}

// Resolve is the tarball of name@version. A package or version the registry does not
// have wraps service.ErrNotFound.
func (r *Registry) Resolve(ctx context.Context, coordinate string) (service.Resolved, error) {
	c, err := r.parseCoordinate(coordinate)
	if err != nil {
		return service.Resolved{}, err
	}
	name, version := c.name, c.version
	scope, _, _ := strings.Cut(name, "/")
	if !strings.HasPrefix(scope, "@") {
		scope = ""
	}
	base := r.server
	if base == "" {
		if base, err = r.files.registry(scope); err != nil {
			return service.Resolved{}, fmt.Errorf("npm: %w", err)
		}
	}
	body, err := r.packument(ctx, scope, strings.TrimSuffix(base, "/")+"/"+url.PathEscape(name))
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
	auth, err := r.authorization(scope, v.Dist.Tarball)
	if err != nil {
		return service.Resolved{}, fmt.Errorf("npm: %w", err)
	}
	return service.Resolved{URL: v.Dist.Tarball, Name: path.Base(v.Dist.Tarball), Authorization: auth, Verify: v.Dist.verify()}, nil
}

// authorization is the header value that a request of a package of scope to rawURL needs
// from the host's configuration files; "" for a registry that is an http.servers entry,
// whose credentials the downloader applies, and when none match.
func (r *Registry) authorization(scope, rawURL string) (string, error) {
	if r.server != "" {
		return "", nil
	}
	return r.files.authorization(scope, rawURL)
}

// packument reads the packument at u of a package of scope: with the credentials of the
// http.servers entry that matches, else of the host's configuration files.
func (r *Registry) packument(ctx context.Context, scope, u string) ([]byte, error) {
	auth, err := r.authorization(scope, u)
	if err != nil {
		return nil, err
	}
	accept := service.Header{Name: "Accept", Value: "application/vnd.npm.install-v1+json"}
	var buf bytes.Buffer
	if err := r.dl.DownloadAuthorized(ctx, u, auth, []service.Header{accept}, workspace.LimitWriter(&buf, maxPackument)); err != nil {
		return nil, fmt.Errorf("get packument: %w", err)
	}
	return buf.Bytes(), nil
}

// coordinate is a parsed name@version.
type coordinate struct{ name, version string }

// parseCoordinate splits name@version on the last @, and requires a semver version.
func (r *Registry) parseCoordinate(raw string) (coordinate, error) {
	i := strings.LastIndex(raw, "@")
	if i <= 0 {
		return coordinate{}, fmt.Errorf("%w %q: expected name@version or @scope/name@version", errCoordinate, raw)
	}
	name, version := raw[:i], raw[i+1:]
	if !nameRe.MatchString(name) || !semverRe.MatchString(version) {
		return coordinate{}, fmt.Errorf("%w %q: expected name@version with a semver version, never a tag or a range", errCoordinate, raw)
	}
	return coordinate{name: name, version: version}, nil
}

type dist struct {
	Tarball   string `json:"tarball"`
	Integrity string `json:"integrity"`
	Shasum    string `json:"shasum"`
}

// sriAlgorithms are the Subresource Integrity algorithms read, strongest first.
var sriAlgorithms = []service.Algorithm{service.AlgorithmSHA512, service.AlgorithmSHA256, service.AlgorithmSHA1}

// verify is the integrity check of the tarball: the strongest entry of dist.integrity,
// else dist.shasum (SHA-1), else none.
func (d dist) verify() func() (hash.Hash, []byte) {
	entries := strings.Fields(d.Integrity)
	for _, alg := range sriAlgorithms {
		for _, e := range entries {
			prefix, digest, ok := strings.Cut(e, "-")
			if !ok || prefix != string(alg) {
				continue
			}
			digest, _, _ = strings.Cut(digest, "?")
			if want, err := base64.StdEncoding.DecodeString(digest); err == nil {
				return func() (hash.Hash, []byte) { return alg.New(), want }
			}
		}
	}
	if want, err := hex.DecodeString(d.Shasum); err == nil && len(want) > 0 {
		return func() (hash.Hash, []byte) { return service.AlgorithmSHA1.New(), want }
	}
	return nil
}
