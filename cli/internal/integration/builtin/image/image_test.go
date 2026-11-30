package image

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

// registryHost is the host of the mocked registry, which the library reaches over plain HTTP.
const registryHost = "registry.test"

// serve mocks a registry: every request is served by h. It returns the transport and the host.
func serve(t *testing.T, h http.Handler) (http.RoundTripper, string) {
	t.Helper()
	rt := &MockBasedRoundTripper{}
	rt.Test(t)
	rt.On("RoundTrip", mock.Anything).Return(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		served := r
		if r.Body == nil {
			served = r.Clone(r.Context())
			served.Body = http.NoBody
		}
		h.ServeHTTP(rec, served)
		res := rec.Result()
		res.Request = r
		return res, nil
	})
	return rt, registryHost
}

// status is a registry that answers every request with code.
func status(t *testing.T, code int) (http.RoundTripper, string) {
	t.Helper()
	return serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }))
}

// fails is a transport error: the connection to the registry failed.
func fails(t *testing.T, err error) (http.RoundTripper, string) {
	t.Helper()
	rt := &MockBasedRoundTripper{}
	rt.Test(t)
	rt.On("RoundTrip", mock.Anything).Return(func(*http.Request) (*http.Response, error) { return nil, err })
	return rt, registryHost
}

// anonymous is a keychain that knows no credentials, so the host's own never leaks in.
func anonymous() authn.Keychain {
	return authn.NewMultiKeychain()
}

func newReader(t *testing.T, rt http.RoundTripper, platform string) *Reader {
	t.Helper()
	r, err := New(rt, platform)
	require.NoError(t, err)
	r.keychain = anonymous()
	return r
}

func push(t *testing.T, rt http.RoundTripper, ref string, platform v1.Platform, labels map[string]string) v1.Hash {
	t.Helper()
	img, err := mutate.ConfigFile(empty.Image, &v1.ConfigFile{
		Architecture: platform.Architecture, OS: platform.OS, Config: v1.Config{Labels: labels},
	})
	require.NoError(t, err)
	r, err := name.ParseReference(ref)
	require.NoError(t, err)
	require.NoError(t, remote.Write(r, img, remote.WithTransport(rt)))
	d, err := img.Digest()
	require.NoError(t, err)
	return d
}

type entry struct {
	platform v1.Platform
	labels   map[string]string
}

func pushIndex(t *testing.T, rt http.RoundTripper, ref string, entries ...entry) v1.Hash {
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
	require.NoError(t, remote.WriteIndex(r, idx, remote.WithTransport(rt)))
	d, err := idx.Digest()
	require.NoError(t, err)
	return d
}

var (
	amd64 = v1.Platform{OS: "linux", Architecture: "amd64"}
	arm64 = v1.Platform{OS: "linux", Architecture: "arm64"}
)

func TestReaderDigest(t *testing.T) {
	rt, host := serve(t, registry.New())
	single := push(t, rt, host+"/app:1.0", amd64, nil)
	push(t, rt, host+"/other:1.0", amd64, map[string]string{"x": "y"})
	alias := push(t, rt, host+"/app:stable", amd64, nil)
	index := pushIndex(t, rt, host+"/multi:1.0", entry{amd64, nil}, entry{arm64, nil})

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
			r := newReader(t, rt, "linux/amd64")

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
		r := newReader(t, rt, "linux/amd64")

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
		r := newReader(t, rt, "linux/amd64")

		// Act
		a, _ := r.Digest(t.Context(), host+"/app:1.0")
		b, _ := r.Digest(t.Context(), host+"/other:1.0")

		// Assert
		assert.NotEqual(t, a, b)
	})
}

func TestReaderLabels(t *testing.T) {
	rt, host := serve(t, registry.New())
	push(t, rt, host+"/app:1.0", amd64, map[string]string{"org.opencontainers.image.version": "1.0"})
	push(t, rt, host+"/bare:1.0", amd64, nil)
	pushIndex(t, rt, host+"/multi:1.0", entry{amd64, map[string]string{"arch": "amd64"}}, entry{arm64, map[string]string{"arch": "arm64"}})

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
			r := newReader(t, rt, tt.platform)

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
	badGateway, host := status(t, http.StatusBadGateway)
	refused, _ := fails(t, &net.OpError{Op: "dial", Net: "tcp", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}})
	tests := []struct {
		name string
		rt   http.RoundTripper
	}{
		{name: "a 502", rt: badGateway},
		{name: "a refused connection", rt: refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newReader(t, tt.rt, "linux/amd64")

			// Act
			_, err := r.Digest(t.Context(), host+"/app:1.0")

			// Assert
			require.ErrorIs(t, err, workspace.ErrRetryable)
		})
	}
}

func TestReaderMakesOneRequestForAFailingRegistry(t *testing.T) {
	// Arrange
	var requests atomic.Int32
	rt, host := serve(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	r := newReader(t, rt, "linux/amd64")

	// Act
	_, err := r.Digest(t.Context(), host+"/app:1.0")

	// Assert
	require.ErrorIs(t, err, workspace.ErrRetryable)
	assert.EqualValues(t, 1, requests.Load(), "the toolkit owns the retries")
}

func TestReaderDoesNotRetryTheOtherFailures(t *testing.T) {
	unauthorized, host := status(t, http.StatusUnauthorized)
	notFound, _ := status(t, http.StatusNotFound)
	tests := []struct {
		name    string
		rt      http.RoundTripper
		wantErr error
		wantMsg string
	}{
		{name: "a 401", rt: unauthorized, wantMsg: "401"},
		{name: "a 404", rt: notFound, wantErr: service.ErrNotFound, wantMsg: "404 Not Found: service: not found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newReader(t, tt.rt, "linux/amd64")

			// Act
			_, err := r.Digest(t.Context(), host+"/app:1.0")

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			assert.NotErrorIs(t, err, workspace.ErrRetryable)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
		})
	}
}

func TestNewPlatform(t *testing.T) {
	tests := []struct {
		name     string
		platform string
		wantErr  error
	}{
		{name: "os and arch", platform: "linux/amd64"},
		{name: "with a variant", platform: "linux/arm/v7"},
		{name: "malformed", platform: "a/b/c/d", wantErr: errPlatform},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := New(nil, tt.platform)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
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
	rt, host := serve(t, registry.New())
	push(t, rt, host+"/app:1.0", amd64, nil)
	base := &counting{next: rt}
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

type fixed struct{ cfg authn.AuthConfig }

func (f fixed) Resolve(authn.Resource) (authn.Authenticator, error) {
	return authn.FromConfig(f.cfg), nil
}

// authenticated is a registry that serves one image only to the login ci:secret.
func authenticated(t *testing.T) (http.RoundTripper, string) {
	t.Helper()
	inner := registry.New()
	rt, host := serve(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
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
	require.NoError(t, remote.Write(ref, img, remote.WithAuth(&authn.Basic{Username: "ci", Password: "secret"}), remote.WithTransport(rt)))
	return rt, host
}

func TestReaderAuthenticatesWithTheKeychain(t *testing.T) {
	// Arrange
	rt, host := authenticated(t)
	r, err := New(rt, "linux/amd64")
	require.NoError(t, err)
	r.keychain = fixed{authn.AuthConfig{Username: "ci", Password: "secret"}}

	// Act
	_, err = r.Digest(t.Context(), host+"/app:1.0")

	// Assert
	require.NoError(t, err)
}

func TestReaderWithoutALoginIsRefused(t *testing.T) {
	// Arrange
	rt, host := authenticated(t)
	r := newReader(t, rt, "linux/amd64")

	// Act
	_, err := r.Digest(t.Context(), host+"/app:1.0")

	// Assert
	require.ErrorContains(t, err, "401")
	assert.NotErrorIs(t, err, service.ErrNotFound)
}
