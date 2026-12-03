package builtin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/container"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/image"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/maven"
	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/npm"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/process"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/execution/integration/service/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
	"github.com/raitonbl/sauron/cli/pkg/procgroup"
)

func TestAwaitProbesOnThePollSchedule(t *testing.T) {
	poll := []watch.Option{watch.WithInterval(time.Second, 5*time.Second)}
	tests := []struct {
		name      string
		wait      time.Duration
		answers   []error
		wantCalls []time.Duration
		wantErr   error
		wantMsg   string
	}{
		{
			name:      "a registry that has it at once is probed once",
			wait:      time.Minute,
			answers:   []error{nil},
			wantCalls: []time.Duration{0},
		},
		{
			name:      "the wait backs off until the registry has it",
			wait:      time.Minute,
			answers:   []error{service.ErrNotFound, workspace.ErrRetryable, service.ErrNotFound, nil},
			wantCalls: []time.Duration{0, time.Second, 3 * time.Second, 7 * time.Second},
		},
		{
			name:      "no wait is one probe",
			wait:      0,
			answers:   []error{service.ErrNotFound},
			wantCalls: []time.Duration{0},
			wantErr:   service.ErrNotFound,
			wantMsg:   "service: not found",
		},
		{
			name:      "another failure ends it at once",
			wait:      time.Minute,
			answers:   []error{service.ErrNotFound, errBoom},
			wantCalls: []time.Duration{0, time.Second},
			wantErr:   errBoom,
			wantMsg:   "boom",
		},
		{
			name:      "the wait ends while the registry still does not have it",
			wait:      4 * time.Second,
			answers:   []error{service.ErrNotFound},
			wantCalls: []time.Duration{0, time.Second, 3 * time.Second},
			wantErr:   service.ErrNotFound,
			wantMsg:   "service: not found: watch: expired: context deadline exceeded",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				start := time.Now()
				var calls []time.Duration
				probe := func(context.Context) (string, error) {
					calls = append(calls, time.Since(start))
					return "found", tt.answers[min(len(calls)-1, len(tt.answers)-1)]
				}

				// Act
				_, err := await(t.Context(), poll, tt.wait, probe)

				// Assert
				require.ErrorIs(t, err, tt.wantErr)
				if tt.wantErr != nil {
					assert.EqualError(t, err, tt.wantMsg)
				}
				assert.Equal(t, tt.wantCalls, calls)
			})
		})
	}
}

func TestNewToolkitFactory(t *testing.T) {
	// Arrange
	cfg := config.Configuration{
		Execution: config.Execution{Poll: config.Poll{Initial: time.Second, Max: 5 * time.Second}},
		Archive:   config.Archive{MaxEntries: 10, MaxSavedEntrySize: 1 << 20},
		Registries: config.Registries{
			Maven:     config.Registry{PullWait: time.Minute, Retry: config.Retry{MaxAttempts: 4, Backoff: time.Second}},
			Npm:       config.NpmRegistry{Registry: config.Registry{PullWait: 2 * time.Minute}},
			Container: config.ContainerRegistry{Provider: config.ProviderPodman, PullWait: 3 * time.Minute},
		},
	}
	s := openState(t)
	source := &servicemock.MockBasedArtifactSource{}
	ws := workspace.New(s, workspace.Options{})

	// Act
	factory, err := newToolkitFactory(cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, new(procgroup.Registry), zap.NewNop())
	require.NoError(t, err)
	tk, ok := factory(ws, s, s, source).(*toolkit)
	require.True(t, ok)
	other, ok := factory(ws, s, s, source).(*toolkit)
	require.True(t, ok)

	// Assert
	assert.Same(t, ws, tk.ws)
	assert.Equal(t, source, tk.source)
	assert.NotNil(t, tk.downloader)
	assert.NotNil(t, tk.hasher)
	assert.NotNil(t, tk.archiver)
	assert.Equal(t, int64(1<<20), tk.maxSavedEntrySize)
	assert.Len(t, tk.poll, 2, "the interval and the progress")
	mavenResolver, ok := tk.registries[service.PackageEcosystemMaven].resolver.(retryingResolver)
	require.True(t, ok)
	assert.IsType(t, &maven.Resolver{}, mavenResolver.resolver)
	assert.Equal(t, config.Retry{MaxAttempts: 4, Backoff: time.Second}, mavenResolver.retry)
	assert.Equal(t, time.Minute, tk.registries[service.PackageEcosystemMaven].pullWait)
	npmResolver, ok := tk.registries[service.PackageEcosystemNPM].resolver.(retryingResolver)
	require.True(t, ok)
	assert.IsType(t, &npm.Registry{}, npmResolver.resolver)
	assert.Equal(t, 2*time.Minute, tk.registries[service.PackageEcosystemNPM].pullWait)
	images, ok := tk.images.(retryingImageReader)
	require.True(t, ok)
	assert.IsType(t, &image.Reader{}, images.imageReader)
	assert.Equal(t, 3*time.Minute, tk.imagePullWait)
	assert.IsType(t, &process.Runner{}, tk.runner)
	assert.Same(t, tk.runner, other.runner, "the tools are built once")
	assert.IsType(t, &container.Containers{}, tk.containers)
	assert.NotSame(t, tk.containers, other.containers, "each scenario has its containers")
	assert.NotSame(t, tk.archiver, other.archiver, "each scenario has its archive checks")
}

func TestNewToolkitFactoryUnusableMavenSettingsFailOnlyMaven(t *testing.T) {
	// Arrange
	settings := filepath.Join(t.TempDir(), "settings.xml")
	require.NoError(t, os.WriteFile(settings, []byte("<settings>"), 0o600))
	cfg := config.Configuration{HostFiles: config.HostFiles{MavenSettings: settings}}
	s := openState(t)

	// Act
	factory, err := newToolkitFactory(cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, new(procgroup.Registry), zap.NewNop())
	require.NoError(t, err)
	tk, ok := factory(workspace.New(s, workspace.Options{}), s, s, &servicemock.MockBasedArtifactSource{}).(*toolkit)
	require.True(t, ok)
	_, resolveErr := tk.registries[service.PackageEcosystemMaven].resolver.Resolve(t.Context(), "org.acme:app:1.0")

	// Assert
	assert.ErrorContains(t, resolveErr, "http: maven settings file")
	assert.NotNil(t, tk.registries[service.PackageEcosystemNPM].resolver)
}

func TestNewToolkitFactoryRefusesAPlatformThatDoesNotParse(t *testing.T) {
	// Arrange
	cfg := config.Configuration{Registries: config.Registries{Container: config.ContainerRegistry{Platform: "linux"}}}

	// Act
	_, err := newToolkitFactory(cfg, config.BuildInfo{Name: "sauron"}, &http.Client{}, new(procgroup.Registry), zap.NewNop())

	// Assert
	assert.EqualError(t, err, `image: platform "linux": want os/arch[/variant]`)
}

func TestToolkitCleanup(t *testing.T) {
	errOther := errors.New("other")
	tests := []struct {
		name    string
		undos   []error
		wantErr []error
	}{
		{name: "nothing started"},
		{name: "every undo, the last pushed first", undos: []error{nil, nil}},
		{name: "a failed undo stops none of the others", undos: []error{errBoom, nil, errOther}, wantErr: []error{errBoom, errOther}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tk := &toolkit{}
			var ran []int
			for i, err := range tt.undos {
				tk.undo.Push(func(context.Context) error { ran = append(ran, i); return err })
			}

			// Act
			err := tk.Cleanup(t.Context())
			again := tk.Cleanup(t.Context())

			// Assert
			for _, want := range tt.wantErr {
				assert.ErrorIs(t, err, want)
			}
			if tt.wantErr == nil {
				require.NoError(t, err)
			}
			require.NoError(t, again, "each undo runs once")
			want := []int{}
			for i := range slices.Backward(tt.undos) {
				want = append(want, i)
			}
			assert.Equal(t, want, append([]int{}, ran...))
		})
	}
}

// Returns the class file of `class Hello`, whose main prints "hello", written by hand so no JDK
// builds the tests: version 52 (Java 8), no constructor, no branch, so it needs no stack map.
func helloClass() []byte {
	var b bytes.Buffer
	u2 := func(v int) { b.WriteByte(byte(v >> 8)); b.WriteByte(byte(v)) }
	utf8 := func(s string) { b.WriteByte(1); u2(len(s)); b.WriteString(s) }
	ref := func(tag byte, refs ...int) {
		b.WriteByte(tag)
		for _, r := range refs {
			u2(r)
		}
	}
	const classTag, stringTag, fieldTag, methodTag, nameTypeTag = 7, 8, 9, 10, 12
	b.Write([]byte{0xca, 0xfe, 0xba, 0xbe})
	u2(0)
	u2(52)
	u2(22)
	ref(classTag, 2)                                        // #1
	utf8("Hello")                                           // #2
	ref(classTag, 4)                                        // #3
	utf8("java/lang/Object")                                // #4
	utf8("main")                                            // #5
	utf8("([Ljava/lang/String;)V")                          // #6
	utf8("Code")                                            // #7
	ref(fieldTag, 9, 11)                                    // #8 System.out
	ref(classTag, 10)                                       // #9
	utf8("java/lang/System")                                // #10
	ref(nameTypeTag, 12, 13)                                // #11
	utf8("out")                                             // #12
	utf8("Ljava/io/PrintStream;")                           // #13
	ref(stringTag, 15)                                      // #14
	utf8("hello")                                           // #15
	ref(methodTag, 17, 19)                                  // #16 PrintStream.println
	ref(classTag, 18)                                       // #17
	utf8("java/io/PrintStream")                             // #18
	ref(nameTypeTag, 20, 21)                                // #19
	utf8("println")                                         // #20
	utf8("(Ljava/lang/String;)V")                           // #21
	u2(0x0021)                                              // public super
	u2(1)                                                   // this
	u2(3)                                                   // super
	u2(0)                                                   // interfaces
	u2(0)                                                   // fields
	u2(1)                                                   // methods
	u2(0x0009)                                              // public static
	u2(5)                                                   // main
	u2(6)                                                   // ([Ljava/lang/String;)V
	u2(1)                                                   // attributes
	u2(7)                                                   // Code
	code := []byte{0xb2, 0, 8, 0x12, 14, 0xb6, 0, 16, 0xb1} // getstatic #8, ldc #14, invokevirtual #16, return
	u2(0)                                                   // attribute length, a u4
	u2(2 + 2 + 4 + len(code) + 2 + 2)                       //
	u2(2)                                                   // max stack
	u2(1)                                                   // max locals
	u2(0)                                                   // code length, a u4
	u2(len(code))                                           //
	b.Write(code)
	u2(0) // exception table
	u2(0) // code attributes
	u2(0) // class attributes
	return b.Bytes()
}

func mavenRepository(t *testing.T, jar []byte) (*http.Client, string) {
	t.Helper()
	const path = "/org/example/hello/1.0.0/hello-1.0.0.jar"
	sum := sha256.Sum256(jar)
	rt := &builtinmock.MockBasedRoundTripper{}
	rt.Test(t)
	rt.On("RoundTrip", request(http.MethodGet, path)).Return(func(r *http.Request) (*http.Response, error) {
		return bodyResponse(http.StatusOK, "", string(jar))(r)
	})
	rt.On("RoundTrip", request(http.MethodGet, path+".sha256")).Return(
		bodyResponse(http.StatusOK, "", hex.EncodeToString(sum[:])+"  hello-1.0.0.jar\n"))
	rt.On("RoundTrip", mock.Anything).Return(bodyResponse(http.StatusNotFound, "", ""))
	return &http.Client{Transport: rt}, "https://maven.test"
}

// Skips the test unless a java on PATH runs, as macOS's stub does not without a JDK.
func requireJava(t *testing.T, cfg config.Commands) {
	t.Helper()
	res, err := process.New(cfg, "SAURON", new(procgroup.Registry)).Run(t.Context(), service.Command{Path: "java", Args: []string{"-version"}})
	if err != nil || res.ExitCode != 0 {
		t.Skip("no java runs on this host")
	}
}

func TestToolkitEndToEnd(t *testing.T) {
	jar := zipOf(t, member{name: "META-INF/MANIFEST.MF", body: "Manifest-Version: 1.0\r\nMain-Class: Hello\r\n\r\n"}, member{name: "Hello.class", body: string(helloClass())})
	commands := config.Commands{MaxOutput: 1 << 20}
	tests := []struct {
		name  string
		setup func(t *testing.T, s *runtime.State)
		act   func(ctx context.Context, tk Toolkit) error
	}{
		{
			name:  "a jar of a Maven repository, fetched and run with java",
			setup: func(t *testing.T, _ *runtime.State) { requireJava(t, commands) },
			act: func(ctx context.Context, tk Toolkit) error {
				const hello = "org.example:hello:1.0.0"
				return errors.Join(
					tk.PackageShouldExist(ctx, service.PackageEcosystemMaven, hello),
					tk.PackageShouldNotExist(ctx, service.PackageEcosystemMaven, "org.example:hello:2.0.0"),
					second(tk.PackageIsDownloaded(ctx, service.PackageEcosystemMaven, hello, "hello")),
					tk.ArchiveShouldContainEntry(ctx, "hello", "Hello.class"),
					second(tk.JarIsRun(ctx, "hello", nil)),
					tk.ExitCodeShouldBe(ctx, 0),
					tk.OutputShouldContain(ctx, "hello"),
				)
			},
		},
		{
			name: "a script run in a new folder, its exit code and outputs kept",
			setup: func(_ *testing.T, s *runtime.State) {
				scenarioFile(s, "cli", "#!/bin/sh\n[ -z \"$(ls -A)\" ] && echo \"empty $1\"\necho oops >&2\nexit 3\n")
			},
			act: func(ctx context.Context, tk Toolkit) error {
				return errors.Join(
					second(tk.FileIsRun(ctx, "cli", []string{"folder"})),
					tk.ExitCodeShouldBe(ctx, 3),
					tk.OutputShouldContain(ctx, "empty folder"),
					tk.ErrorOutputShouldContain(ctx, "oops"),
				)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			client, repoURL := mavenRepository(t, jar)
			cfg := config.Configuration{
				HTTP:       config.HTTP{Servers: map[string]config.Server{"repo": {URL: repoURL, Security: config.Security{Type: config.SecurityBearer, Token: "t"}}}},
				Registries: config.Registries{Maven: config.Registry{Server: "repo"}, Container: config.ContainerRegistry{Provider: config.ProviderDocker}},
				Execution:  config.Execution{Commands: commands},
			}
			factory, err := newToolkitFactory(cfg, config.BuildInfo{Name: "sauron"}, client, new(procgroup.Registry), zap.NewNop())
			require.NoError(t, err)
			s := openState(t)
			s.SetDir(t.TempDir())
			tt.setup(t, s)
			tk := factory(workspace.New(s, workspace.Options{MaxAttempts: 1}), s, s, &servicemock.MockBasedArtifactSource{})

			// Act
			err = tt.act(t.Context(), tk)

			// Assert
			require.NoError(t, err)
			require.NoError(t, tk.Cleanup(t.Context()))
		})
	}
}
