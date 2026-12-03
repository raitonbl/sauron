package npm

import (
	"crypto/sha1"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func TestParseCoordinate(t *testing.T) {
	tests := []struct {
		name        string
		coordinate  string
		wantName    string
		wantVersion string
	}{
		{name: "unscoped", coordinate: "left-pad@1.3.0", wantName: "left-pad", wantVersion: "1.3.0"},
		{name: "scoped", coordinate: "@acme/tool@2.0.1", wantName: "@acme/tool", wantVersion: "2.0.1"},
		{name: "a prerelease and build", coordinate: "tool@1.0.0-rc.1+build.5", wantName: "tool", wantVersion: "1.0.0-rc.1+build.5"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := (&Registry{}).parseCoordinate(tt.coordinate)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, coordinate{name: tt.wantName, version: tt.wantVersion}, got)
		})
	}
}

func TestParseCoordinateRefuses(t *testing.T) {
	tests := []struct {
		name       string
		coordinate string
	}{
		{name: "a dist-tag", coordinate: "tool@latest"},
		{name: "a range", coordinate: "tool@^1.0.0"},
		{name: "a partial version", coordinate: "tool@1.0"},
		{name: "no version", coordinate: "tool"},
		{name: "a scoped name with no version", coordinate: "@acme/tool"},
		{name: "an empty name", coordinate: "@1.0.0"},
		{name: "a scope without a name", coordinate: "@acme@1.0.0"},
		{name: "an empty version", coordinate: "tool@"},
		{name: "empty", coordinate: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&Registry{}).parseCoordinate(tt.coordinate)

			// Assert
			require.ErrorIs(t, err, errCoordinate)
			assert.ErrorContains(t, err, "name@version")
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

// boom fails with errServer; a path without a packument is not found.
func newPackumentRegistry(t *testing.T, packuments map[string]map[string]dist) *MockBasedDownloader {
	t.Helper()
	dl := &MockBasedDownloader{}
	dl.Test(t)
	for path, versions := range packuments {
		wrapped := map[string]any{}
		for v, d := range versions {
			wrapped[v] = map[string]dist{"dist": d}
		}
		body, err := json.Marshal(map[string]any{"versions": wrapped})
		require.NoError(t, err)
		dl.On("DownloadAuthorized", mock.Anything, testRegistry+path, mock.Anything, mock.Anything, mock.Anything).
			Return(func(w io.Writer) error {
				_, err := w.Write(body)
				return err
			})
	}
	dl.On("DownloadAuthorized", mock.Anything, testRegistry+"/boom", mock.Anything, mock.Anything, mock.Anything).Return(errServer)
	dl.On("DownloadAuthorized", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(service.ErrNotFound)
	return dl
}

func newTestRegistry(t *testing.T, cfg config.NpmRegistry, servers map[string]config.Server, dl downloader, files map[string]string) *Registry {
	t.Helper()
	paths := hostFiles(t, files)
	r, err := New(cfg, servers, dl, zap.NewNop(), paths.npmrc, paths.pnpmrc, paths.yarnrc, paths.yarnrcYML)
	require.NoError(t, err)
	return r
}

func atRegistry(t *testing.T, dl downloader) *Registry {
	t.Helper()
	return newTestRegistry(t, config.NpmRegistry{}, nil, dl, map[string]string{npmrcName: "registry=" + testRegistry + "/\n"})
}

func newDownloader(t *testing.T) *MockBasedDownloader {
	t.Helper()
	dl := new(MockBasedDownloader)
	dl.Test(t)
	t.Cleanup(func() { dl.AssertExpectations(t) })
	return dl
}

func serve(dl *MockBasedDownloader, url, authorization, body string, err error) {
	dl.On("DownloadAuthorized", mock.Anything, url, authorization, acceptHeaders, mock.Anything).
		Run(func(args mock.Arguments) { _, _ = io.WriteString(args.Get(4).(io.Writer), body) }).
		Return(err).Once()
}

func TestRegistryResolve(t *testing.T) {
	const data = "tarball bytes"
	tests := []struct {
		name       string
		coordinate string
		packuments map[string]map[string]dist
		wantURL    string
		wantName   string
		wantVerify bool
	}{
		{
			name:       "an unscoped package",
			coordinate: "tool@1.0.0",
			packuments: map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: testRegistry + "/tool/-/tool-1.0.0.tgz", Integrity: sri512(data)}}},
			wantURL:    testRegistry + "/tool/-/tool-1.0.0.tgz", wantName: "tool-1.0.0.tgz", wantVerify: true,
		},
		{
			name:       "a scoped package escapes the slash",
			coordinate: "@acme/tool@1.0.0",
			packuments: map[string]map[string]dist{"/@acme%2Ftool": {"1.0.0": {Tarball: testRegistry + "/@acme/tool/-/tool-1.0.0.tgz", Shasum: sha1Hex(data)}}},
			wantURL:    testRegistry + "/@acme/tool/-/tool-1.0.0.tgz", wantName: "tool-1.0.0.tgz", wantVerify: true,
		},
		{
			name:       "no integrity checks nothing",
			coordinate: "tool@1.0.0",
			packuments: map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: testRegistry + "/tool.tgz"}}},
			wantURL:    testRegistry + "/tool.tgz", wantName: "tool.tgz",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := atRegistry(t, newPackumentRegistry(t, tt.packuments))

			// Act
			got, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantURL, got.URL)
			assert.Equal(t, tt.wantName, got.Name)
			assert.Equal(t, tt.wantVerify, got.Verify != nil)
		})
	}
}

func TestRegistryResolveRefuses(t *testing.T) {
	tests := []struct {
		name       string
		coordinate string
		packuments map[string]map[string]dist
		wantErr    error
	}{
		{name: "a missing package", coordinate: "ghost@1.0.0", wantErr: service.ErrNotFound},
		{
			name:       "a missing version",
			coordinate: "tool@2.0.0",
			packuments: map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: testRegistry + "/tool.tgz"}}},
			wantErr:    service.ErrNotFound,
		},
		{
			name:       "a version with no tarball",
			coordinate: "tool@1.0.0",
			packuments: map[string]map[string]dist{"/tool": {"1.0.0": {}}},
			wantErr:    errPackument,
		},
		{name: "a dist-tag", coordinate: "tool@latest", wantErr: errCoordinate},
		{name: "a server error", coordinate: "boom@1.0.0", wantErr: errServer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := atRegistry(t, newPackumentRegistry(t, tt.packuments))

			// Act
			_, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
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
			tt.dist.Tarball = testRegistry + "/tool.tgz"
			r := atRegistry(t, newPackumentRegistry(t, map[string]map[string]dist{"/tool": {"1.0.0": tt.dist}}))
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
	reg := newPackumentRegistry(t, map[string]map[string]dist{"/tool": {"1.0.0": {Tarball: testRegistry + "/tool.tgz"}}})
	r := newTestRegistry(t, config.NpmRegistry{}, nil, reg, map[string]string{npmrcName: "registry=" + testRegistry + "/\n//npm.test/:_authToken=tok\n"})

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	reg.AssertNumberOfCalls(t, "DownloadAuthorized", 1)
	reg.AssertCalled(t, "DownloadAuthorized", mock.Anything, testRegistry+"/tool", "Bearer tok", acceptHeaders, mock.Anything)
	assert.Equal(t, "Bearer tok", got.Authorization)
}

func TestRegistryResolveThroughAServer(t *testing.T) {
	servers := map[string]config.Server{"internal": {URL: "https://npm.example.com/repo/"}}
	const packument = "https://npm.example.com/repo/@acme%2Ftool"
	tests := []struct {
		name    string
		body    string
		err     error
		wantErr error
	}{
		{name: "found", body: `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`},
		{name: "not found", err: service.ErrNotFound, wantErr: service.ErrNotFound},
		{name: "another error", err: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dl := newDownloader(t)
			serve(dl, packument, "", tt.body, tt.err)
			r := newTestRegistry(t, config.NpmRegistry{Server: "internal"}, servers, dl, nil)

			// Act
			got, err := r.Resolve(t.Context(), "@acme/tool@1.0.0")

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "https://npm.example.com/repo/tool.tgz", got.URL)
			assert.Empty(t, got.Authorization, "the downloader applies the server's credentials")
		})
	}
}

func TestRegistryResolveReadsTheNpmrcPackumentThroughTheDownloader(t *testing.T) {
	// Arrange
	dl := newDownloader(t)
	serve(dl, "https://npm.example.com/repo/@acme%2Ftool", "Bearer tok", `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`, nil)
	r := newTestRegistry(t, config.NpmRegistry{}, nil, dl, map[string]string{npmrcName: "registry=https://npm.example.com/repo/\n//npm.example.com/repo/:_authToken=tok\n"})

	// Act
	got, err := r.Resolve(t.Context(), "@acme/tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "https://npm.example.com/repo/tool.tgz", got.URL)
}

func TestRegistryResolveUsesTheCredentialOfThePackagesScope(t *testing.T) {
	const body = `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/tool.tgz"}}}}`
	files := map[string]string{yarnrcYMLName: "npmRegistryServer: \"https://npm.example.com/\"\nnpmAuthToken: corp\nnpmScopes:\n  oss:\n    npmAuthToken: oss\n"}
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
			// Arrange
			dl := newDownloader(t)
			serve(dl, tt.url, tt.want, body, nil)
			r := newTestRegistry(t, config.NpmRegistry{Client: config.ClientYarn}, nil, dl, files)

			// Act
			got, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Authorization)
		})
	}
}

func TestRegistryResolveRefusesAPackumentOverTheLimitOnEitherBranch(t *testing.T) {
	// Arrange
	oversized := &MockBasedDownloader{}
	oversized.On("DownloadAuthorized", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
		Return(func(w io.Writer) error {
			_, err := w.Write(make([]byte, maxPackument+1))
			return err
		})
	servers := map[string]config.Server{"internal": {URL: testRegistry}}
	tests := []struct {
		name string
		cfg  config.NpmRegistry
	}{
		{name: "an http.servers entry", cfg: config.NpmRegistry{Registry: config.Registry{Server: "internal"}}},
		{name: ".npmrc", cfg: config.NpmRegistry{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRegistry(t, tt.cfg, servers, oversized, map[string]string{npmrcName: "registry=" + testRegistry + "/\n"})

			// Act
			_, err := r.Resolve(t.Context(), "tool@1.0.0")

			// Assert
			require.ErrorIs(t, err, workspace.ErrTooLarge)
			assert.ErrorContains(t, err, "npm: tool@1.0.0: get packument: ")
		})
	}
}

func TestRegistryErrorsCarryTheNpmPrefixOnce(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		act   func(t *testing.T, paths hostPaths) error
	}{
		{
			name:  "a client file that is not valid",
			files: map[string]string{yarnrcYMLName: "npmScopes: [a"},
			act: func(t *testing.T, paths hostPaths) error {
				_, err := New(config.NpmRegistry{}, nil, newDownloader(t), zap.NewNop(), paths.npmrc, paths.pnpmrc, paths.yarnrc, paths.yarnrcYML)
				return err
			},
		},
		{
			name:  "a registry that names an unset variable",
			files: map[string]string{npmrcName: "registry=${NPM_TEST_UNSET_REGISTRY}\n"},
			act: func(t *testing.T, paths hostPaths) error {
				r, err := New(config.NpmRegistry{}, nil, newDownloader(t), zap.NewNop(), paths.npmrc, paths.pnpmrc, paths.yarnrc, paths.yarnrcYML)
				require.NoError(t, err)
				_, err = r.Resolve(t.Context(), "tool@1.0.0")
				return err
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			paths := hostFiles(t, tt.files)

			// Act
			err := tt.act(t, paths)

			// Assert
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), "npm: "), err.Error())
			assert.Equal(t, 1, strings.Count(err.Error(), "npm:"), err.Error())
		})
	}
}

func TestRegistryServerWinsOverEveryFile(t *testing.T) {
	// Arrange
	dl := newDownloader(t)
	serve(dl, "https://npm.example.com/repo/tool", "", `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`, nil)
	files := map[string]string{
		npmrcName:     "registry=https://npmrc.example.com/\n//npm.example.com/repo/:_authToken=npmrc\n",
		yarnrcYMLName: "npmRegistryServer: \"https://berry.example.com/\"\nnpmAuthToken: berry\n",
	}
	servers := map[string]config.Server{"internal": {URL: "https://npm.example.com/repo/"}}
	r := newTestRegistry(t, config.NpmRegistry{Server: "internal", Client: config.ClientAuto}, servers, dl, files)

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Empty(t, got.Authorization)
}

func TestRegistryResolveReadsTheClientsFiles(t *testing.T) {
	// Arrange
	dl := newDownloader(t)
	serve(dl, "https://npm.example.com/repo/tool", "Bearer berry", `{"versions":{"1.0.0":{"dist":{"tarball":"https://npm.example.com/repo/tool.tgz"}}}}`, nil)
	files := map[string]string{
		yarnrcYMLName: "npmRegistryServer: \"https://npm.example.com/repo\"\nnpmRegistries:\n  \"//npm.example.com/repo\":\n    npmAuthToken: berry\n",
	}
	r := newTestRegistry(t, config.NpmRegistry{Client: config.ClientYarn}, nil, dl, files)

	// Act
	got, err := r.Resolve(t.Context(), "tool@1.0.0")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "Bearer berry", got.Authorization)
}
