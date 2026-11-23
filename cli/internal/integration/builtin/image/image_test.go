package image

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
)

// serve starts an in-process registry and returns its host, which the library reaches
// over plain HTTP.
func serve(t *testing.T, h http.Handler) string {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return strings.TrimPrefix(s.URL, "http://")
}

// anonymous is a keychain that knows no credentials, so the host's own never leaks in.
func anonymous() authn.Keychain {
	return authn.NewMultiKeychain()
}

func newReader(t *testing.T, platform string) *Reader {
	t.Helper()
	r, err := New(nil, platform)
	require.NoError(t, err)
	r.keychain = anonymous()
	return r
}

// push writes an image with the labels for platform under ref, and returns its digest.
func push(t *testing.T, ref string, platform v1.Platform, labels map[string]string) v1.Hash {
	t.Helper()
	img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{
		Architecture: platform.Architecture, OS: platform.OS, Config: v1.Config{Labels: labels},
	})
	require.NoError(t, err)
	r, err := name.ParseReference(ref)
	require.NoError(t, err)
	require.NoError(t, remote.Write(r, img))
	d, err := img.Digest()
	require.NoError(t, err)
	return d
}

// entry is one image of an index.
type entry struct {
	platform v1.Platform
	labels   map[string]string
}

// pushIndex writes a multi-arch index of one image per platform under ref, and returns
// its digest.
func pushIndex(t *testing.T, ref string, entries ...entry) v1.Hash {
	t.Helper()
	var idx v1.ImageIndex = empty.Index
	for _, e := range entries {
		img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{
			Architecture: e.platform.Architecture, OS: e.platform.OS, Config: v1.Config{Labels: e.labels},
		})
		require.NoError(t, err)
		idx = mutate.AppendManifests(idx, mutate.IndexAddendum{
			Add: img, Platform: &e.platform,
		})
	}
	r, err := name.ParseReference(ref)
	require.NoError(t, err)
	require.NoError(t, remote.WriteIndex(r, idx))
	d, err := idx.Digest()
	require.NoError(t, err)
	return d
}

var (
	amd64 = v1.Platform{OS: "linux", Architecture: "amd64"}
	arm64 = v1.Platform{OS: "linux", Architecture: "arm64"}
)

func TestReaderDigest(t *testing.T) {
	host := serve(t, registry.New())
	single := push(t, host+"/app:1.0", amd64, nil)
	push(t, host+"/other:1.0", amd64, map[string]string{"x": "y"})
	alias := push(t, host+"/app:stable", amd64, nil)
	index := pushIndex(t, host+"/multi:1.0", entry{amd64, nil}, entry{arm64, nil})

	tests := []struct {
		name    string
		image   string
		want    string
		wantErr error
	}{
		{name: "a tag", image: host + "/app:1.0", want: single.String()},
		{name: "another tag of the same image", image: host + "/app:stable", want: alias.String()},
		{name: "a digest", image: host + "/app@" + single.String(), want: single.String()},
		{name: "a multi-arch tag is its index", image: host + "/multi:1.0", want: index.String()},
		{name: "a missing tag", image: host + "/app:9.9", wantErr: service.ErrNotFound},
		{name: "a missing repository", image: host + "/nope:1.0", wantErr: service.ErrNotFound},
		{name: "an untagged reference", image: host + "/app", wantErr: errReference},
		{name: "a malformed reference", image: "Not A Ref:1", wantErr: errReference},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newReader(t, "linux/amd64")

			// Act
			got, err := r.Digest(t.Context(), tt.image)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
	t.Run("two tags of one image share a digest", func(t *testing.T) {
		// Arrange
		r := newReader(t, "linux/amd64")

		// Act
		a, errA := r.Digest(t.Context(), host+"/app:1.0")
		b, errB := r.Digest(t.Context(), host+"/app:stable")

		// Assert
		require.NoError(t, errA)
		require.NoError(t, errB)
		assert.Equal(t, a, b)
	})
	t.Run("different images differ", func(t *testing.T) {
		// Arrange
		r := newReader(t, "linux/amd64")

		// Act
		a, _ := r.Digest(t.Context(), host+"/app:1.0")
		b, _ := r.Digest(t.Context(), host+"/other:1.0")

		// Assert
		assert.NotEqual(t, a, b)
	})
}

func TestReaderLabels(t *testing.T) {
	host := serve(t, registry.New())
	push(t, host+"/app:1.0", amd64, map[string]string{"org.opencontainers.image.version": "1.0"})
	push(t, host+"/bare:1.0", amd64, nil)
	pushIndex(t, host+"/multi:1.0", entry{amd64, map[string]string{"arch": "amd64"}}, entry{arm64, map[string]string{"arch": "arm64"}})

	tests := []struct {
		name     string
		platform string
		image    string
		want     map[string]string
		wantErr  error
	}{
		{name: "a single image", platform: "linux/amd64", image: host + "/app:1.0", want: map[string]string{"org.opencontainers.image.version": "1.0"}},
		{name: "no labels", platform: "linux/amd64", image: host + "/bare:1.0", want: nil},
		{name: "the platform's image of an index", platform: "linux/arm64", image: host + "/multi:1.0", want: map[string]string{"arch": "arm64"}},
		{name: "another platform's image of an index", platform: "linux/amd64", image: host + "/multi:1.0", want: map[string]string{"arch": "amd64"}},
		{name: "a platform the index lacks", platform: "linux/s390x", image: host + "/multi:1.0", wantErr: errPlatform},
		{name: "a missing tag", platform: "linux/amd64", image: host + "/app:9.9", wantErr: service.ErrNotFound},
		{name: "an untagged reference", platform: "linux/amd64", image: host + "/app", wantErr: errReference},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newReader(t, tt.platform)

			// Act
			got, err := r.Labels(t.Context(), tt.image)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReaderMarksTransientFailures(t *testing.T) {
	status := func(code int) string {
		return serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
	}
	closed := httptest.NewServer(http.NotFoundHandler())
	closedHost := strings.TrimPrefix(closed.URL, "http://")
	closed.Close()
	tests := []struct {
		name      string
		host      string
		retryable bool
	}{
		{name: "a 502", host: status(http.StatusBadGateway), retryable: true},
		{name: "a refused connection", host: closedHost, retryable: true},
		{name: "a 401", host: status(http.StatusUnauthorized)},
		{name: "a 404", host: status(http.StatusNotFound)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newReader(t, "linux/amd64")

			// Act
			_, err := r.Digest(t.Context(), tt.host+"/app:1.0")

			// Assert
			require.Error(t, err)
			assert.Equal(t, tt.retryable, errors.Is(err, workspace.ErrRetryable))
		})
	}
}

func TestNewPlatform(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		wantErr  bool
	}{
		{name: "os and arch", platform: "linux/amd64"},
		{name: "with a variant", platform: "linux/arm/v7"},
		{name: "malformed", platform: "a/b/c/d", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := New(nil, tt.platform)

			// Assert
			if tt.wantErr {
				require.ErrorIs(t, err, errPlatform)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestNewDefaultsToTheHostsPlatform(t *testing.T) {
	// Act
	r, err := New(nil, "")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "linux/"+runtime.GOARCH, r.platform.String())
}

// counting counts the requests that pass through it.
type counting struct {
	n    atomic.Int32
	next http.RoundTripper
}

func (c *counting) RoundTrip(req *http.Request) (*http.Response, error) {
	c.n.Add(1)
	return c.next.RoundTrip(req)
}

func TestReaderUsesTheBaseTransport(t *testing.T) {
	// Arrange
	host := serve(t, registry.New())
	push(t, host+"/app:1.0", amd64, nil)
	base := &counting{next: http.DefaultTransport}
	r, err := New(base, "linux/amd64")
	require.NoError(t, err)
	r.keychain = anonymous()

	// Act
	_, errDigest := r.Digest(t.Context(), host+"/app:1.0")
	_, errLabels := r.Labels(t.Context(), host+"/app:1.0")

	// Assert
	require.NoError(t, errDigest)
	require.NoError(t, errLabels)
	assert.Positive(t, base.n.Load())
}

// fixed is a keychain that answers every registry with one login.
type fixed struct{ cfg authn.AuthConfig }

func (f fixed) Resolve(authn.Resource) (authn.Authenticator, error) {
	return authn.FromConfig(f.cfg), nil
}

func TestReaderAuthenticatesWithTheKeychain(t *testing.T) {
	// Arrange
	inner := registry.New()
	host := serve(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if user, pass, ok := req.BasicAuth(); !ok || user != "ci" || pass != "secret" {
			w.Header().Set("Www-Authenticate", `Basic realm="registry"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		inner.ServeHTTP(w, req)
	}))
	img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{})
	require.NoError(t, err)
	ref, err := name.ParseReference(host + "/app:1.0")
	require.NoError(t, err)
	require.NoError(t, remote.Write(ref, img, remote.WithAuth(&authn.Basic{Username: "ci", Password: "secret"})))
	tests := []struct {
		name     string
		keychain authn.Keychain
		wantErr  bool
	}{
		{name: "the right login", keychain: fixed{authn.AuthConfig{Username: "ci", Password: "secret"}}},
		{name: "no login", keychain: anonymous(), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r, err := New(nil, "linux/amd64")
			require.NoError(t, err)
			r.keychain = tt.keychain

			// Act
			_, err = r.Digest(t.Context(), host+"/app:1.0")

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.NotErrorIs(t, err, service.ErrNotFound)
				return
			}
			require.NoError(t, err)
		})
	}
}
