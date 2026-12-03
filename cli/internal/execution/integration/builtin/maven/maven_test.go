package maven

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

const repo = "https://repo.test"

var errServer = errors.New("500 Internal Server Error")

// A path mapped to "!" fails; a path not mapped is not found.
func newRepository(t *testing.T, files map[string]string) *MockBasedDownloader {
	t.Helper()
	d := &MockBasedDownloader{}
	d.Test(t)
	for path, body := range files {
		call := d.On("Download", mock.Anything, repo+path, mock.Anything, mock.Anything)
		if body == "!" {
			call.Return(errServer)
			continue
		}
		call.Return(func(w io.Writer) error {
			_, err := io.WriteString(w, body)
			return err
		})
	}
	d.On("Download", mock.Anything, mock.Anything, mock.Anything, mock.Anything).Return(service.ErrNotFound)
	return d
}

func downloadedPaths(d *MockBasedDownloader) []string {
	paths := make([]string, 0, len(d.Calls))
	for _, call := range d.Calls {
		paths = append(paths, strings.TrimPrefix(call.Arguments.String(1), repo))
	}
	return paths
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

func TestParseCoordinate(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want coordinate
	}{
		{name: "group artifact version", in: "org.acme:app:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", version: "1.0"}},
		{name: "with an extension", in: "org.acme:app:zip:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "zip", version: "1.0"}},
		{name: "with an extension and a classifier", in: "org.acme:app:jar:sources:1.0", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", classifier: "sources", version: "1.0"}},
		{name: "a snapshot", in: "org.acme:app:1.0-SNAPSHOT", want: coordinate{group: "org.acme", artifact: "app", extension: "jar", version: "1.0-SNAPSHOT"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := (&Resolver{}).parseCoordinate(tt.in)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseCoordinateRefuses(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		wantMsg string
	}{
		{name: "no version", in: "org.acme:app", wantMsg: "expected"},
		{name: "an empty version", in: "org.acme:app:", wantMsg: "expected"},
		{name: "an empty group", in: ":app:1.0", wantMsg: "expected"},
		{name: "a classifier without an extension", in: "org.acme:app::sources:1.0", wantMsg: "expected"},
		{name: "too many parts", in: "org.acme:app:jar:sources:x:1.0", wantMsg: "expected"},
		{name: "an implicit latest", in: "org.acme:app:LATEST", wantMsg: "exact version"},
		{name: "an implicit release", in: "org.acme:app:RELEASE", wantMsg: "exact version"},
		{name: "a version range", in: "org.acme:app:[1.0,2.0)", wantMsg: "exact version"},
		{name: "a version in a path", in: "org.acme:app:../1.0", wantMsg: "expected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			_, err := (&Resolver{}).parseCoordinate(tt.in)

			// Assert
			require.ErrorIs(t, err, errCoordinate)
			assert.ErrorContains(t, err, tt.wantMsg)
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := New(repo, newRepository(t, tt.files))

			// Act
			got, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, repo+tt.wantPath, got.URL)
			assert.Equal(t, tt.wantName, got.Name)
		})
	}
}

func TestResolveWaitsForAMissingFile(t *testing.T) {
	tests := []struct {
		name       string
		coordinate string
	}{
		{name: "a release", coordinate: "org.acme:app:1.0"},
		{name: "a snapshot", coordinate: "org.acme:app:1.0-SNAPSHOT"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := New(repo, newRepository(t, nil))

			// Act
			_, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.ErrorIs(t, err, service.ErrNotFound)
		})
	}
}

func TestResolveRefuses(t *testing.T) {
	tests := []struct {
		name       string
		coordinate string
		files      map[string]string
		wantErr    error
		wantMsg    string
	}{
		{
			name:       "a registry failure is not a missing release",
			coordinate: "org.acme:app:1.0",
			files:      map[string]string{"/org/acme/app/1.0/app-1.0.jar": "!"},
			wantErr:    errServer,
			wantMsg:    `maven: "org.acme:app:1.0": 500 Internal Server Error`,
		},
		{
			name:       "a coordinate that does not parse",
			coordinate: "org.acme:app",
			wantErr:    errCoordinate,
			wantMsg:    "expected",
		},
		{
			name:       "malformed snapshot metadata",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": "<metadata>"},
			wantMsg:    "maven-metadata.xml",
		},
		{
			name:       "snapshot metadata that fails is not a missing snapshot",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": "!"},
			wantErr:    errServer,
			wantMsg:    "maven: 500 Internal Server Error",
		},
		{
			name:       "snapshot metadata over the read limit",
			coordinate: "org.acme:app:1.0-SNAPSHOT",
			files:      map[string]string{"/org/acme/app/1.0-SNAPSHOT/maven-metadata.xml": strings.Repeat("x", maxRead+1)},
			wantErr:    workspace.ErrTooLarge,
			wantMsg:    "maven: ",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := New(repo, newRepository(t, tt.files))

			// Act
			_, err := r.Resolve(t.Context(), tt.coordinate)

			// Assert
			require.ErrorContains(t, err, tt.wantMsg)
			assert.NotErrorIs(t, err, service.ErrNotFound)
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := newRepository(t, tt.files)

			// Act
			got, err := New(repo, r).Resolve(t.Context(), "org.acme:app:1.0")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.wantHits, downloadedPaths(r))
			h, want := got.Verify()
			assert.Equal(t, tt.wantSize, h.Size())
			assert.Equal(t, tt.wantWant, hex.EncodeToString(want))
		})
	}
}

func TestResolveWithNoSidecarChecksNothing(t *testing.T) {
	// Arrange
	const jar = "/org/acme/app/1.0/app-1.0.jar"
	r := newRepository(t, map[string]string{jar: "bytes"})

	// Act
	got, err := New(repo, r).Resolve(t.Context(), "org.acme:app:1.0")

	// Assert
	require.NoError(t, err)
	assert.Nil(t, got.Verify)
	assert.Equal(t, []string{jar, jar + ".sha512", jar + ".sha256", jar + ".sha1"}, downloadedPaths(r))
}

func TestResolveRefusesASidecar(t *testing.T) {
	const (
		jar  = "/org/acme/app/1.0/app-1.0.jar"
		body = "bytes"
	)
	tests := []struct {
		name    string
		files   map[string]string
		wantErr error
		wantMsg string
	}{
		{name: "a sidecar that is not a digest", files: map[string]string{jar: body, jar + ".sha512": "not a digest"}, wantErr: errChecksumFile, wantMsg: ".sha512"},
		{name: "a sidecar of the wrong length", files: map[string]string{jar: body, jar + ".sha512": sum256(body)}, wantErr: errChecksumFile, wantMsg: ".sha512"},
		{name: "a sidecar that fails is not skipped", files: map[string]string{jar: body, jar + ".sha512": "!"}, wantErr: errServer, wantMsg: "maven: 500 Internal Server Error"},
		{name: "a sidecar over the read limit", files: map[string]string{jar: body, jar + ".sha512": strings.Repeat("0", maxRead+1)}, wantErr: workspace.ErrTooLarge, wantMsg: "maven: "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			r := New(repo, newRepository(t, tt.files))

			// Act
			_, err := r.Resolve(t.Context(), "org.acme:app:1.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.NotErrorIs(t, err, service.ErrNotFound)
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		repository string
		want       string
	}{
		{name: "defaults to Maven Central", want: mavenCentralURL},
		{name: "drops a trailing slash", repository: "https://nexus.local/repository/maven-public/", want: "https://nexus.local/repository/maven-public"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := New(tt.repository, newRepository(t, nil))

			// Assert
			assert.Equal(t, tt.want, got.repositoryURL)
		})
	}
}
