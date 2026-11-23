package npm

import (
	"context"
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/delfimarime/sauron/cli/internal/app/config"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func TestParseCoordinate(t *testing.T) {
	tests := []struct {
		name        string
		coordinate  string
		wantName    string
		wantVersion string
		wantErr     bool
	}{
		{name: "unscoped", coordinate: "left-pad@1.3.0", wantName: "left-pad", wantVersion: "1.3.0"},
		{name: "scoped", coordinate: "@acme/tool@2.0.1", wantName: "@acme/tool", wantVersion: "2.0.1"},
		{name: "a prerelease and build", coordinate: "tool@1.0.0-rc.1+build.5", wantName: "tool", wantVersion: "1.0.0-rc.1+build.5"},
		{name: "a dist-tag", coordinate: "tool@latest", wantErr: true},
		{name: "a range", coordinate: "tool@^1.0.0", wantErr: true},
		{name: "a partial version", coordinate: "tool@1.0", wantErr: true},
		{name: "no version", coordinate: "tool", wantErr: true},
		{name: "a scoped name with no version", coordinate: "@acme/tool", wantErr: true},
		{name: "an empty name", coordinate: "@1.0.0", wantErr: true},
		{name: "a scope without a name", coordinate: "@acme@1.0.0", wantErr: true},
		{name: "an empty version", coordinate: "tool@", wantErr: true},
		{name: "empty", coordinate: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			name, version, err := parseCoordinate(tt.coordinate)

			// Assert
			if tt.wantErr {
				require.ErrorIs(t, err, errCoordinate)
				assert.Contains(t, err.Error(), "name@version")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantName, name)
			assert.Equal(t, tt.wantVersion, version)
		})
	}
}

func sri512(data string) string {
	sum := sha512.Sum512([]byte(data))
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:])
}

func sha1Hex(data string) string {
	sum := sha1.Sum([]byte(data))
	return hex.EncodeToString(sum[:])
}

// registry serves packuments by escaped path, and records each request.
type registry struct {
	*httptest.Server
	packuments map[string]map[string]dist
	requests   []*http.Request
}

func newRegistry(t *testing.T) *registry {
	t.Helper()
	r := &registry{packuments: map[string]map[string]dist{}}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.requests = append(r.requests, req)
		if req.URL.Path == "/boom" {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		versions, ok := r.packuments[req.URL.EscapedPath()]
		if !ok {
			http.NotFound(w, req)
			return
		}
		wrapped := map[string]any{}
		for v, d := range versions {
			wrapped[v] = map[string]dist{"dist": d}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"versions": wrapped})
	}))
	t.Cleanup(r.Close)
	return r
}

// fetcher is a downloader that GETs over HTTP, as builtin/http does: a 404 wraps
// service.ErrNotFound, and the authorization it is given goes on the request.
type fetcher struct{}

func (fetcher) DownloadAuthorized(ctx context.Context, url, authorization string, headers []service.Header, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	for _, h := range headers {
		req.Header.Set(h.Name, h.Value)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return service.ErrNotFound
	case res.StatusCode != http.StatusOK:
		return errors.New(res.Status)
	}
	_, err = io.Copy(w, res.Body)
	return err
}

// newTestRegistry reads packuments through dl, or over HTTP when it is nil.
func newTestRegistry(t *testing.T, cfg config.NpmRegistry, servers map[string]config.Server, dl downloader, url string) *Registry {
	t.Helper()
	t.Setenv("NPM_CONFIG_USERCONFIG", "/home/.npmrc")
	if url != "" {
		t.Setenv("NPM_CONFIG_REGISTRY", url)
	}
	if dl == nil {
		dl = fetcher{}
	}
	r, err := New(cfg, servers, dl, afero.NewMemMapFs(), zap.NewNop())
	require.NoError(t, err)
	return r
}

func TestRegistryResolve(t *testing.T) {
	const data = "tarball bytes"
	tests := []struct {
		name         string
		coordinate   string
		packuments   func(url string) map[string]map[string]dist
		wantURL      string
		wantName     string
		wantVerify   bool
		wantNotFound bool
		wantErr      bool
	}{
		{
			name:       "an unscoped package",
			coordinate: "tool@1.0.0",
			packuments: func(url string) map[string]map[string]dist {
				return map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: url + "/tool/-/tool-1.0.0.tgz", Integrity: sri512(data)}}}
			},
			wantURL: "/tool/-/tool-1.0.0.tgz", wantName: "tool-1.0.0.tgz", wantVerify: true,
		},
		{
			name:       "a scoped package escapes the slash",
			coordinate: "@acme/tool@1.0.0",
			packuments: func(url string) map[string]map[string]dist {
				return map[string]map[string]dist{"/@acme%2Ftool": {"1.0.0": {Tarball: url + "/@acme/tool/-/tool-1.0.0.tgz", Shasum: sha1Hex(data)}}}
			},
			wantURL: "/@acme/tool/-/tool-1.0.0.tgz", wantName: "tool-1.0.0.tgz", wantVerify: true,
		},
		{
			name:       "no integrity checks nothing",
			coordinate: "tool@1.0.0",
			packuments: func(url string) map[string]map[string]dist {
				return map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: url + "/tool.tgz"}}}
			},
			wantURL: "/tool.tgz", wantName: "tool.tgz",
		},
		{
			name:         "a missing package",
			coordinate:   "ghost@1.0.0",
			packuments:   func(string) map[string]map[string]dist { return nil },
			wantNotFound: true,
		},
		{
			name:       "a missing version",
			coordinate: "tool@2.0.0",
			packuments: func(url string) map[string]map[string]dist {
				return map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: url + "/tool.tgz"}}}
			},
			wantNotFound: true,
		},
		{
			name:       "a version with no tarball",
			coordinate: "tool@1.0.0",
			packuments: func(string) map[string]map[string]dist {
				return map[string]map[string]dist{"/tool": {"1.0.0": {}}}
			},
			wantErr: true,
		},
		{name: "a dist-tag", coordinate: "tool@latest", packuments: func(string) map[string]map[string]dist { return nil }, wantErr: true},
		{name: "a server error", coordinate: "boom@1.0.0", packuments: func(string) map[string]map[string]dist { return nil }, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := newRegistry(t)
			srv.packuments = tt.packuments(srv.URL)
			r := newTestRegistry(t, config.NpmRegistry{}, nil, nil, srv.URL)

			// Act
			got, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			switch {
			case tt.wantNotFound:
				require.ErrorIs(t, err, service.ErrNotFound)
			case tt.wantErr:
				require.Error(t, err)
				assert.NotErrorIs(t, err, service.ErrNotFound)
			default:
				require.NoError(t, err)
				assert.Equal(t, srv.URL+tt.wantURL, got.URL)
				assert.Equal(t, tt.wantName, got.Name)
				assert.Equal(t, tt.wantVerify, got.Verify != nil)
			}
		})
	}
}

func TestResolvedVerify(t *testing.T) {
	const data = "tarball bytes"
	sum512 := sha512.Sum512([]byte(data))
	sum1 := sha1.Sum([]byte(data))
	tests := []struct {
		name     string
		dist     dist
		wantSize int
		wantWant []byte
	}{
		{name: "integrity", dist: dist{Integrity: sri512(data)}, wantSize: sha512.Size, wantWant: sum512[:]},
		{name: "the strongest of several", dist: dist{Integrity: "sha1-AAAA " + sri512(data)}, wantSize: sha512.Size, wantWant: sum512[:]},
		{name: "integrity over shasum", dist: dist{Integrity: sri512(data), Shasum: sha1Hex("other")}, wantSize: sha512.Size, wantWant: sum512[:]},
		{name: "shasum", dist: dist{Shasum: sha1Hex(data)}, wantSize: sha1.Size, wantWant: sum1[:]},
		{name: "an unknown algorithm falls to shasum", dist: dist{Integrity: "md4-AAAA", Shasum: sha1Hex(data)}, wantSize: sha1.Size, wantWant: sum1[:]},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			srv := newRegistry(t)
			tt.dist.Tarball = srv.URL + "/tool.tgz"
			srv.packuments["/tool"] = map[string]dist{"1.0.0": tt.dist}
			r := newTestRegistry(t, config.NpmRegistry{}, nil, nil, srv.URL)
			got, err := r.Resolve(t.Context(), "tool@1.0.0")
			require.NoError(t, err)
			require.NotNil(t, got.Verify)

			// Act
			h, want := got.Verify()

			// Assert
			assert.Equal(t, tt.wantSize, h.Size())
			assert.Equal(t, tt.wantWant, want)
		})
	}
}

func TestRegistryResolveSendsCredentials(t *testing.T) {
	// Arrange
	srv := newRegistry(t)
	srv.packuments["/tool"] = map[string]dist{"1.0.0": {Tarball: srv.URL + "/tool.tgz"}}
	t.Setenv("NPM_CONFIG_USERCONFIG", "/home/.npmrc")
	fs := afero.NewMemMapFs()
	host := srv.Listener.Addr().String()
	require.NoError(t, afero.WriteFile(fs, "/home/.npmrc", []byte("registry="+srv.URL+"/\n//"+host+"/:_authToken=tok\n"), 0o600))
	r, err := New(config.NpmRegistry{}, nil, fetcher{}, fs, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	require.Len(t, srv.requests, 1)
	assert.Equal(t, "Bearer tok", srv.requests[0].Header.Get("Authorization"))
	assert.Equal(t, "application/vnd.npm.install-v1+json", srv.requests[0].Header.Get("Accept"))
	assert.Equal(t, "Bearer tok", got.Authorization)
}

func TestRegistryResolveThroughAServer(t *testing.T) {
	servers := map[string]config.Server{"internal": {URL: "https://npm.example.com/repo/"}}
	body := `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`
	tests := []struct {
		name    string
		coord   string
		err     error
		body    string
		wantErr bool
		// wantNotFound is whether the error is service.ErrNotFound.
		wantNotFound bool
	}{
		{name: "found", coord: "@acme/tool@1.0.0", body: body},
		{name: "not found", coord: "@acme/tool@1.0.0", err: service.ErrNotFound, wantErr: true, wantNotFound: true},
		{name: "another error", coord: "@acme/tool@1.0.0", err: errors.New("401 Unauthorized"), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dl := new(MockBasedDownloader)
			dl.On("DownloadAuthorized", mock.Anything, "https://npm.example.com/repo/@acme%2Ftool", "", mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), tt.body) }).
				Return(tt.err)
			r := newTestRegistry(t, config.NpmRegistry{Server: "internal"}, servers, dl, "")

			// Act
			got, err := r.Resolve(t.Context(), tt.coord)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.Equal(t, tt.wantNotFound, errors.Is(err, service.ErrNotFound))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "https://npm.example.com/repo/tool.tgz", got.URL)
			assert.Empty(t, got.Authorization, "the downloader applies the server's credentials")
			dl.AssertExpectations(t)
		})
	}
}

func TestNewRefusesAnUnknownServer(t *testing.T) {
	// Act
	_, err := New(config.NpmRegistry{Server: "ghost"}, nil, nil, afero.NewMemMapFs(), zap.NewNop())

	// Assert
	require.Error(t, err)
}

func TestRegistryResolveReadsTheNpmrcPackumentThroughTheDownloader(t *testing.T) {
	// Arrange
	t.Setenv("NPM_CONFIG_USERCONFIG", "/home/.npmrc")
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "/home/.npmrc", []byte("registry=https://npm.example.com/repo/\n//npm.example.com/repo/:_authToken=tok\n"), 0o600))
	accept := []service.Header{{Name: "Accept", Value: "application/vnd.npm.install-v1+json"}}
	body := `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`
	dl := new(MockBasedDownloader)
	dl.On("DownloadAuthorized", mock.Anything, "https://npm.example.com/repo/@acme%2Ftool", "Bearer tok", accept, mock.Anything).
		Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), body) }).
		Return(nil)
	r, err := New(config.NpmRegistry{}, nil, dl, fs, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := r.Resolve(t.Context(), "@acme/tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "https://npm.example.com/repo/tool.tgz", got.URL)
	dl.AssertExpectations(t)
}

func TestRegistryResolveUsesTheCredentialOfThePackagesScope(t *testing.T) {
	// Arrange
	fs := afero.NewMemMapFs()
	require.NoError(t, afero.WriteFile(fs, "/home/.yarnrc.yml", []byte("npmRegistryServer: \"https://npm.example.com/\"\nnpmAuthToken: corp\nnpmScopes:\n  oss:\n    npmAuthToken: oss\n"), 0o600))
	t.Setenv("NPM_CONFIG_USERCONFIG", "/home/.npmrc")
	t.Setenv("HOME", "/home")
	body := `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/tool.tgz"}}}}`
	tests := []struct {
		name       string
		coordinate string
		url        string
		want       string
	}{
		{name: "a scoped package", coordinate: "@oss/tool@1.0.0", url: "https://npm.example.com/@oss%2Ftool", want: "Bearer oss"},
		{name: "an unscoped package", coordinate: "tool@1.0.0", url: "https://npm.example.com/tool", want: "Bearer corp"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dl := new(MockBasedDownloader)
			dl.On("DownloadAuthorized", mock.Anything, tt.url, tt.want, mock.Anything, mock.Anything).
				Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), body) }).
				Return(nil)
			r, err := New(config.NpmRegistry{Client: config.ClientYarn}, nil, dl, fs, zap.NewNop())
			require.NoError(t, err)

			// Act
			got, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Authorization)
			dl.AssertExpectations(t)
		})
	}
}

func TestRegistryResolveRefusesAPackumentOverTheLimitOnEitherBranch(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(make([]byte, maxPackument+1))
	}))
	t.Cleanup(srv.Close)
	servers := map[string]config.Server{"internal": {URL: srv.URL}}
	tests := []struct {
		name string
		cfg  config.NpmRegistry
	}{
		{name: "an http.servers entry", cfg: config.NpmRegistry{Registry: config.Registry{Server: "internal"}}},
		{name: ".npmrc", cfg: config.NpmRegistry{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRegistry(t, tt.cfg, servers, nil, srv.URL)

			// Act
			_, err := r.Resolve(t.Context(), "tool@1.0.0")

			// Assert
			require.ErrorIs(t, err, errPackument)
			assert.ErrorContains(t, err, "larger than")
		})
	}
}

func TestRegistryServerWinsOverEveryFile(t *testing.T) {
	// Arrange
	fs := hostFiles(t, map[string]string{
		"/home/.npmrc":      "registry=https://npmrc.example.com/\n//npm.example.com/repo/:_authToken=npmrc\n",
		"/home/.yarnrc.yml": "npmRegistryServer: \"https://berry.example.com/\"\nnpmAuthToken: berry\n",
	})
	body := `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`
	dl := new(MockBasedDownloader)
	dl.On("DownloadAuthorized", mock.Anything, "https://npm.example.com/repo/tool", "", mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), body) }).
		Return(nil)
	cfg := config.NpmRegistry{Server: "internal", Client: config.ClientAuto}
	servers := map[string]config.Server{"internal": {URL: "https://npm.example.com/repo/"}}
	r, err := New(cfg, servers, dl, fs, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Empty(t, got.Authorization)
	dl.AssertExpectations(t)
}

func TestRegistryResolveReadsTheClientsFiles(t *testing.T) {
	// Arrange
	fs := hostFiles(t, map[string]string{
		"/home/.yarnrc.yml": "npmRegistryServer: \"https://npm.example.com/repo\"\nnpmRegistries:\n  \"//npm.example.com/repo\":\n    npmAuthToken: berry\n",
	})
	accept := []service.Header{{Name: "Accept", Value: "application/vnd.npm.install-v1+json"}}
	body := `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`
	dl := new(MockBasedDownloader)
	dl.On("DownloadAuthorized", mock.Anything, "https://npm.example.com/repo/tool", "Bearer berry", accept, mock.Anything).
		Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), body) }).
		Return(nil)
	r, err := New(config.NpmRegistry{Client: config.ClientYarn}, nil, dl, fs, zap.NewNop())
	require.NoError(t, err)

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "Bearer berry", got.Authorization)
	dl.AssertExpectations(t)
}
