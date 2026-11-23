package maven

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

// httpGetter is the downloader of a test: a 404 wraps service.ErrNotFound, as the real one.
type httpGetter struct{}

func (httpGetter) Download(ctx context.Context, url string, _ []service.Header, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err //nolint:wrapcheck // a test double
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err //nolint:wrapcheck // a test double
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return fmt.Errorf("GET %s: %w", url, service.ErrNotFound)
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("GET %s: %s", url, res.Status)
	}
	_, err = io.Copy(w, res.Body)
	return err //nolint:wrapcheck // a test double
}

// repository serves files by path; a path mapped to "!" answers 500.
type repository struct {
	mu   sync.Mutex
	hits []string
}

func newRepository(t *testing.T, files map[string]string) (*repository, string) {
	t.Helper()
	r := &repository{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		r.mu.Lock()
		r.hits = append(r.hits, req.URL.Path)
		r.mu.Unlock()
		body, ok := files[req.URL.Path]
		switch {
		case !ok:
			w.WriteHeader(http.StatusNotFound)
		case body == "!":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = io.WriteString(w, body)
		}
	}))
	t.Cleanup(srv.Close)
	return r, srv.URL
}

func sum256(s string) string { d := sha256.Sum256([]byte(s)); return hex.EncodeToString(d[:]) }
func sum512(s string) string { d := sha512.Sum512([]byte(s)); return hex.EncodeToString(d[:]) }

func metadata(snapshot string, versions ...string) string {
	s := "<metadata><versioning>" + snapshot + "<snapshotVersions>"
	for _, v := range versions {
		s += "<snapshotVersion>" + v + "</snapshotVersion>"
	}
	return s + "</snapshotVersions></versioning></metadata>"
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    coordinate
		wantErr string
	}{
		{name: "group artifact version", in: "org.acme:app:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", version: "1.0"}},
		{name: "with an extension", in: "org.acme:app:zip:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "zip", version: "1.0"}},
		{name: "with an extension and a classifier", in: "org.acme:app:jar:sources:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", classifier: "sources", version: "1.0"}},
		{name: "a snapshot", in: "org.acme:app:1.0-SNAPSHOT", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", version: "1.0-SNAPSHOT"}},
		{name: "no version", in: "org.acme:app", wantErr: "expected"},
		{name: "an empty version", in: "org.acme:app:", wantErr: "expected"},
		{name: "an empty group", in: ":app:1.0", wantErr: "expected"},
		{name: "a classifier without an extension", in: "org.acme:app::sources:1.0", wantErr: "expected"},
		{name: "too many parts", in: "org.acme:app:jar:sources:x:1.0", wantErr: "expected"},
		{name: "an implicit latest", in: "org.acme:app:LATEST", wantErr: "exact version"},
		{name: "an implicit release", in: "org.acme:app:RELEASE", wantErr: "exact version"},
		{name: "a version range", in: "org.acme:app:[1.0,2.0)", wantErr: "exact version"},
		{name: "a version in a path", in: "org.acme:app:../1.0", wantErr: "expected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := parse(tt.in)

			// Assert
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.ErrorIs(t, err, errCoordinate)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolve(t *testing.T) {
	const jar = "/org/acme/app/1.0/app-1.0.jar"
	tests := []struct {
		name       string
		coordinate string
		files      map[string]string
		wantPath   string
		wantName   string
		wantErr    string
		wantMissed bool
	}{
		{
			name:       "a release",
			coordinate: "org.acme:app:1.0",
			files:      map[string]string{jar: "bytes"},
			wantPath:   jar, wantName: "app-1.0.jar",
		},
		{
			name:       "an extension and a classifier",
			coordinate: "org.acme:app:zip:sources:1.0",
			files:      map[string]string{"/org/acme/app/1.0/app-1.0-sources.zip": "bytes"},
			wantPath:   "/org/acme/app/1.0/app-1.0-sources.zip", wantName: "app-1.0-sources.zip",
		},
		{
			name:       "a missing release waits",
			coordinate: "org.acme:app:1.0",
			wantErr:    "not found", wantMissed: true,
		},
		{
			name:       "a registry failure is not a missing release",
			coordinate: "org.acme:app:1.0",
			files:      map[string]string{jar: "!"},
			wantErr:    "500",
		},
		{
			name:       "a coordinate that does not parse",
			coordinate: "org.acme:app",
			wantErr:    "expected",
		},
		{
			name:       "a snapshot version matched on extension and classifier",
			coordinate: "org.acme:app:jar:sources:1.0-SNAPSHOT",
			files: map[string]string{
				"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": metadata(
					"<snapshot><timestamp>20240101.120000</timestamp><buildNumber>3</buildNumber></snapshot>",
					"<extension>jar</extension><value>1.0-20240101.120000-3</value>",
					"<classifier>sources</classifier><extension>jar</extension><value>1.0-20240101.120001-4</value>",
				),
				"/org/acme/app/1.0-SNAPSHOT/app-1.0-20240101.120001-4-sources.jar": "bytes",
			},
			wantPath: "/org/acme/app/1.0-SNAPSHOT/app-1.0-20240101.120001-4-sources.jar", wantName: "app-1.0-20240101.120001-4-sources.jar",
		},
		{
			name:       "a snapshot without a matching version uses its timestamp and build number",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files: map[string]string{
				"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": metadata(
					"<snapshot><timestamp>20240101.120000</timestamp><buildNumber>3</buildNumber></snapshot>",
					"<extension>pom</extension><value>1.0-20240101.120000-3</value>",
				),
				"/org/acme/app/1.0-SNAPSHOT/app-1.0-20240101.120000-3.jar": "bytes",
			},
			wantPath: "/org/acme/app/1.0-SNAPSHOT/app-1.0-20240101.120000-3.jar", wantName: "app-1.0-20240101.120000-3.jar",
		},
		{
			name:       "a non-unique snapshot has no metadata and is the literal file",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/app-1.0-SNAPSHOT.jar": "bytes"},
			wantPath:   "/org/acme/app/1.0-SNAPSHOT/app-1.0-SNAPSHOT.jar", wantName: "app-1.0-SNAPSHOT.jar",
		},
		{
			name:       "a snapshot whose metadata names no build is the literal file",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files: map[string]string{
				"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml":   "<metadata><versioning/></metadata>",
				"/org/acme/app/1.0-SNAPSHOT/app-1.0-SNAPSHOT.jar": "bytes",
			},
			wantPath: "/org/acme/app/1.0-SNAPSHOT/app-1.0-SNAPSHOT.jar", wantName: "app-1.0-SNAPSHOT.jar",
		},
		{
			name:       "a missing snapshot waits",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			wantErr:    "not found", wantMissed: true,
		},
		{
			name:       "malformed snapshot metadata",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": "<metadata>"},
			wantErr:    "maven-metadata.xml",
		},
		{
			name:       "snapshot metadata that fails is not a missing snapshot",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": "!"},
			wantErr:    "500",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			_, base := newRepository(t, tt.files)

			// Act
			got, err := New(base, httpGetter{}).Resolve(t.Context(), tt.coordinate)

			// Assert
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Equal(t, tt.wantMissed, errors.Is(err, service.ErrNotFound))
				return
			}
			require.NoError(t, err)
			assert.Equal(t, base+tt.wantPath, got.URL)
			assert.Equal(t, tt.wantName, got.Name)
		})
	}
}

func TestResolveSidecar(t *testing.T) {
	const (
		jar  = "/org/acme/app/1.0/app-1.0.jar"
		body = "bytes"
	)
	tests := []struct {
		name     string
		files    map[string]string
		wantSize int
		wantWant string
		wantNone bool
		wantErr  string
		wantHits []string
	}{
		{
			name:     "sha512 first",
			files:    map[string]string{jar: body, jar + ".sha512": sum512(body), jar + ".sha256": sum256(body)},
			wantSize: sha512.Size, wantWant: sum512(body),
			wantHits: []string{jar, jar + ".sha512"},
		},
		{
			name:     "sha256 without sha512, in the form of sha256sum",
			files:    map[string]string{jar: body, jar + ".sha256": sum256(body) + "  app-1.0.jar\n"},
			wantSize: sha256.Size, wantWant: sum256(body),
			wantHits: []string{jar, jar + ".sha512", jar + ".sha256"},
		},
		{
			name:     "sha1 last",
			files:    map[string]string{jar: body, jar + ".sha1": "A94A8FE5CCB19BA61C4C0873D391E987982FBBD3"},
			wantSize: 20, wantWant: "a94a8fe5ccb19ba61c4c0873d391e987982fbbd3",
			wantHits: []string{jar, jar + ".sha512", jar + ".sha256", jar + ".sha1"},
		},
		{
			name:     "no sidecar checks nothing",
			files:    map[string]string{jar: body},
			wantNone: true,
			wantHits: []string{jar, jar + ".sha512", jar + ".sha256", jar + ".sha1"},
		},
		{
			name:    "a sidecar that is not a digest",
			files:   map[string]string{jar: body, jar + ".sha512": "not a digest"},
			wantErr: ".sha512",
		},
		{
			name:    "a sidecar of the wrong length",
			files:   map[string]string{jar: body, jar + ".sha512": sum256(body)},
			wantErr: ".sha512",
		},
		{
			name:    "a sidecar that fails is not skipped",
			files:   map[string]string{jar: body, jar + ".sha512": "!"},
			wantErr: "500",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			repo, base := newRepository(t, tt.files)

			// Act
			got, err := New(base, httpGetter{}).Resolve(t.Context(), "org.acme:app:1.0")

			// Assert
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.NotErrorIs(t, err, service.ErrNotFound)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantHits, repo.hits)
			if tt.wantNone {
				assert.Nil(t, got.Verify)
				return
			}
			h, want := got.Verify()
			assert.Equal(t, tt.wantSize, h.Size())
			assert.Equal(t, tt.wantWant, hex.EncodeToString(want))
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		repository string
		want       string
	}{
		{name: "defaults to Maven Central", want: Central},
		{name: "drops a trailing slash", repository: "https://nexus.local/repository/maven-public/", want: "https://nexus.local/repository/maven-public"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := New(tt.repository, httpGetter{})

			// Assert
			assert.Equal(t, tt.want, got.base)
		})
	}
}
