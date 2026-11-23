package builtin

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"regexp"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"

	"github.com/delfimarime/sauron/cli/internal/integration/runtime"
	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
	"github.com/delfimarime/sauron/cli/internal/integration/service/workspace"
	"github.com/delfimarime/sauron/plugin-sdk/pkg/watch"
	"github.com/delfimarime/sauron/plugin-sdk/step"
)

const (
	jarCoordinate = "org.example:app:1.0.0"
	jarURL        = "https://repo.local/org/example/app/1.0.0/app-1.0.0.jar"
)

var (
	errNotFound   = fmt.Errorf("maven: %q: %w", jarCoordinate, service.ErrNotFound)
	errBadGateway = workspace.Retryable(errors.New("http: GET https://repo.local: 502 Bad Gateway"))
)

// sha256Of is the Verify of a file whose content is content.
func sha256Of(content string) func() (hash.Hash, []byte) {
	want := sha256.Sum256([]byte(content))
	return func() (hash.Hash, []byte) { return sha256.New(), want[:] }
}

// jar is the file the coordinate resolves to.
var jar = service.Resolved{URL: jarURL, Name: "app-1.0.0.jar", Verify: sha256Of("jar")}

func TestToolkitPackages(t *testing.T) {
	run(t, []toolkitCase{
		{
			name: "a package the registry has",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
		},
		{
			name:     "a package waited for while the registry does not have it",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.npm.On("Resolve", mock.Anything, "app@1.0.0").Return(nil, errNotFound).Twice()
				m.npm.On("Resolve", mock.Anything, "app@1.0.0").Return(service.Resolved{URL: "https://npm.local/app.tgz"}, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemNPM, "app@1.0.0")
			},
		},
		{
			name: "no pull_wait checks once",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantMsg: `maven: "org.example:app:1.0.0": service: not found`,
		},
		{
			name:     "a package still missing when pull_wait ends",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound)
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: watch.ErrExpired,
			wantMsg: `maven: "org.example:app:1.0.0": service: not found: watch: expired: context deadline exceeded`,
		},
		{
			name:     "another error fails at once",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: errBoom,
		},
		{
			name:     "another error after a not found fails as itself",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: errBoom,
			wantMsg: "boom",
		},
		{
			name:     "a transient error is waited out like a not found",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errBadGateway).Once()
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
		},
		{
			name:     "a transient error still there when pull_wait ends",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errBadGateway)
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: workspace.ErrRetryable,
			wantMsg: "http: GET https://repo.local: 502 Bad Gateway: watch: expired: context deadline exceeded",
		},
		{
			name: "no pull_wait fails a transient error at once",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errBadGateway).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: workspace.ErrRetryable,
		},
		{
			name:     "no package, checked once",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldNotExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
		},
		{
			name: "a package that should not exist",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldNotExist(ctx, service.EcosystemMaven, jarCoordinate)
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the maven package org.example:app:1.0.0 exists: " + jarURL,
		},
		{
			name: "absence fails on another error",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.npm.On("Resolve", mock.Anything, "app@1.0.0").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldNotExist(ctx, service.EcosystemNPM, "app@1.0.0")
			},
			wantErr: errBoom,
		},
		{
			name: "an ecosystem with no registry",
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.PackageShouldExist(ctx, "cargo", "app@1.0.0")
			},
			wantErr: service.ErrUnknownEcosystem,
		},
	})
}

func TestToolkitPackageIsDownloaded(t *testing.T) {
	download := func(ctx context.Context, tk *toolkit) error {
		_, err := tk.PackageIsDownloaded(ctx, service.EcosystemMaven, jarCoordinate, "app")
		return err
	}
	run(t, []toolkitCase{
		{
			name: "fetched under the registry's name, verified, with the credential it resolved",
			setup: func(m toolkitMocks, _ *runtime.State) {
				resolved := jar
				resolved.Authorization = "Bearer t"
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(resolved, nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, jarURL, "Bearer t", []service.Header(nil), mock.Anything).Run(writes("jar", 4)).Return(nil).Once()
			},
			act:   download,
			check: hasFile(named("app"), at("1", "app-1.0.0.jar"), "jar"),
		},
		{
			name: "a file the registry publishes no checksum of",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(service.Resolved{URL: jarURL, Name: "app-1.0.0.jar"}, nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, jarURL, "", []service.Header(nil), mock.Anything).Run(writes("jar", 4)).Return(nil).Once()
			},
			act:   download,
			check: hasFile(named("app"), at("1", "app-1.0.0.jar"), "jar"),
		},
		{
			name: "a file that does not match its checksum",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, jarURL, "", []service.Header(nil), mock.Anything).Run(writes("tampered", 4)).Return(nil).Once()
			},
			act:     download,
			wantErr: errIntegrity,
			check:   noFile("app"),
		},
		{
			name:     "waited for, then fetched",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, jarURL, "", []service.Header(nil), mock.Anything).Run(writes("jar", 4)).Return(nil).Once()
			},
			act:   download,
			check: hasFile(named("app"), at("1", "app-1.0.0.jar"), "jar"),
		},
		{
			name: "fetched once while the file is the same",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(jar, nil).Twice()
				m.downloader.On("DownloadAuthorized", mock.Anything, jarURL, "", []service.Header(nil), mock.Anything).Run(writes("jar", 4)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if err := download(ctx, tk); err != nil {
					return err
				}
				_, err := tk.PackageIsDownloaded(ctx, service.EcosystemMaven, jarCoordinate, "same")
				return err
			},
			check: hasFile(named("same"), at("1", "app-1.0.0.jar"), "jar"),
		},
		{
			name: "a SNAPSHOT that moved is fetched anew",
			setup: func(m toolkitMocks, _ *runtime.State) {
				const dir = "https://repo.local/org/example/app/1.0.0-SNAPSHOT/"
				first := service.Resolved{URL: dir + "app-1.0.0-20250101.000000-1.jar", Name: "app-1.0.0-20250101.000000-1.jar"}
				second := service.Resolved{URL: dir + "app-1.0.0-20250102.000000-2.jar", Name: "app-1.0.0-20250102.000000-2.jar"}
				m.maven.On("Resolve", mock.Anything, "org.example:app:1.0.0-SNAPSHOT").Return(first, nil).Once()
				m.maven.On("Resolve", mock.Anything, "org.example:app:1.0.0-SNAPSHOT").Return(second, nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, first.URL, "", []service.Header(nil), mock.Anything).Run(writes("build 1", 4)).Return(nil).Once()
				m.downloader.On("DownloadAuthorized", mock.Anything, second.URL, "", []service.Header(nil), mock.Anything).Run(writes("build 2", 4)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				for range 2 {
					if _, err := tk.PackageIsDownloaded(ctx, service.EcosystemMaven, "org.example:app:1.0.0-SNAPSHOT", "app"); err != nil {
						return err
					}
				}
				return nil
			},
			check: hasFile(named("app"), at("2", "app-1.0.0-20250102.000000-2.jar"), "build 2"),
		},
		{
			name: "a package that cannot be resolved names nothing",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.maven.On("Resolve", mock.Anything, jarCoordinate).Return(nil, errNotFound).Once()
			},
			act:     download,
			wantErr: service.ErrNotFound,
			check:   noFile("app"),
		},
	})
}

func TestToolkitFiles(t *testing.T) {
	notes := func(_ toolkitMocks, s *runtime.State) { scenarioFile(s, "notes", "release 1.0.0\n") }
	digit := regexp.MustCompile(`\d+\.\d+`)
	run(t, []toolkitCase{
		{
			name:  "a file contains a text",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "1.0.0") },
		},
		{
			name:    "a file that does not contain a text",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "2.0.0") },
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: file notes does not contain "2.0.0"`,
		},
		{
			name:  "a file does not contain a text",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotContain(ctx, "notes", "SNAPSHOT") },
		},
		{
			name:    "a file that contains a text it should not",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotContain(ctx, "notes", "release") },
			wantErr: expect.ErrNotMet,
			wantMsg: `expectation not met: file notes contains "release"`,
		},
		{
			name:  "a file matches",
			setup: notes,
			act:   func(ctx context.Context, tk *toolkit) error { return tk.FileShouldMatch(ctx, "notes", digit) },
		},
		{
			name:  "a file that does not match",
			setup: notes,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatch(ctx, "notes", regexp.MustCompile("^v"))
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: file notes does not match `^v`",
		},
		{
			name:  "a file does not match",
			setup: notes,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldNotMatch(ctx, "notes", regexp.MustCompile("^v"))
			},
		},
		{
			name:    "a file that matches what it should not",
			setup:   notes,
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldNotMatch(ctx, "notes", digit) },
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: file notes matches `\\d+\\.\\d+`",
		},
		{
			name:    "a file the scenario does not have",
			act:     func(ctx context.Context, tk *toolkit) error { return tk.FileShouldContain(ctx, "notes", "1.0.0") },
			wantErr: step.ErrNoFile,
		},
	})
}
