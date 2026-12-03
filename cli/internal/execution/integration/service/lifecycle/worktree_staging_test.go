package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

const stagedPackageJSON = `{"name": "web", "version": "1.0.0"}`

func TestWorktreeFileIsStagedWith(t *testing.T) {
	tests := []struct {
		name    string
		branch  func(*Worktree)
		content step.DocString
		want    []Change
		wantErr error
	}{
		{name: "a file on the branch", branch: func(w *Worktree) { onBranch(w, "develop") }, content: step.DocString{Content: "1.0.0"}, want: stagedChanges},
		{name: "a file on the merge request's branch", branch: func(w *Worktree) { onMergeRequest(w, 4, "feature") }, content: step.DocString{Content: "1.0.0"}, want: stagedChanges},
		{name: "no branch", branch: func(*Worktree) {}, content: step.DocString{Content: "1.0.0"}, wantErr: errNoBranch},
		{name: "an empty doc string empties the file", branch: func(w *Worktree) { onBranch(w, "develop") }, want: []Change{{Path: "VERSION"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No host call is expected: a host that is no worktreeStater is not asked about the file.
			fx := newWorktree(t)
			tt.branch(fx.worktree)
			ctx := t.Context()

			// Act
			got, err := fx.worktree.FileIsStagedWith(ctx, "VERSION", tt.content)

			// Assert
			assert.Equal(t, ctx, got)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, fx.worktree.changes)
		})
	}
}

func TestWorktreeFileIsStagedWithAsksAStater(t *testing.T) {
	tests := []struct {
		name   string
		branch func(*Worktree)
		ref    string
		file   File
		want   Change
	}{
		{name: "a file that exists", branch: func(w *Worktree) { onBranch(w, "develop") }, ref: "develop", file: File{Exists: true, Version: "c1"}, want: Change{Path: "VERSION", Content: "2", Exists: true, Version: "c1"}},
		{name: "a file to create", branch: func(w *Worktree) { onBranch(w, "develop") }, ref: "develop", want: Change{Path: "VERSION", Content: "2"}},
		{name: "read from the base of a new branch", branch: func(w *Worktree) { onNewBranch(w, "x", "main") }, ref: "main", want: Change{Path: "VERSION", Content: "2"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newStaterWorktree(t)
			tt.branch(w)
			h.On("Stat", mock.Anything, "VERSION", tt.ref).Return(tt.file, nil).Once()

			// Act
			_, err1 := w.FileIsStagedWith(t.Context(), "VERSION", step.DocString{Content: "1"})
			_, err2 := w.FileIsStagedWith(t.Context(), "VERSION", step.DocString{Content: "2"})

			// Assert
			require.NoError(t, err1)
			require.NoError(t, err2)
			assert.Equal(t, []Change{tt.want}, w.changes, "a second change replaces the first, as first staged against")
		})
	}
}

func TestWorktreeFileIsStagedWithPassesTheStaterError(t *testing.T) {
	// Arrange
	w, h := newStaterWorktree(t)
	onBranch(w, "develop")
	h.On("Stat", mock.Anything, "VERSION", "develop").Return(nil, errBoom)

	// Act
	_, err := w.FileIsStagedWith(t.Context(), "VERSION", step.DocString{Content: "1"})

	// Assert
	require.ErrorIs(t, err, errBoom)
	assert.Empty(t, w.changes)
}

func TestWorktreeVersionIsStaged(t *testing.T) {
	tests := []struct {
		name     string
		eco      service.ManifestEcosystem
		path     string
		readPath string
		version  string
		read     string
		want     string
	}{
		{name: "the maven project version", eco: service.ManifestEcosystemMaven, readPath: "pom.xml", version: "2.0.0", read: "<project><version>1.0.0</version></project>", want: "<project><version>2.0.0</version></project>"},
		{name: "the maven project version in a path", eco: service.ManifestEcosystemMaven, path: "core/pom.xml", readPath: "core/pom.xml", version: "2.0.0", read: "<project><version>1.0.0</version></project>", want: "<project><version>2.0.0</version></project>"},
		{name: "the go version", eco: service.ManifestEcosystemGo, readPath: "go.mod", version: "1.24", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.24\n"},
		{name: "the go version in a path", eco: service.ManifestEcosystemGo, path: "api/go.mod", readPath: "api/go.mod", version: "1.24", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.24\n"},
		{name: "the go toolchain", eco: service.ManifestEcosystemGoToolchain, readPath: "go.mod", version: "go1.24.2", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n"},
		{name: "the go toolchain in a path", eco: service.ManifestEcosystemGoToolchain, path: "api/go.mod", readPath: "api/go.mod", version: "go1.24.2", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			onBranch(fx.worktree, "develop")
			fx.host.On("Read", mock.Anything, tt.readPath, "develop").Return(File{Exists: true, Content: tt.read, Version: "c1"}, nil)
			ctx := t.Context()

			// Act
			got, err := fx.worktree.VersionIsStaged(ctx, tt.eco, tt.path, tt.version)

			// Assert
			assert.Equal(t, ctx, got)
			require.NoError(t, err)
			assert.Equal(t, []Change{{Path: tt.readPath, Content: tt.want, Exists: true, Version: "c1"}}, fx.worktree.changes)
		})
	}
}

const (
	lockfileV3  = "{\n  \"name\": \"web\",\n  \"version\": \"1.0.0\",\n  \"lockfileVersion\": 3,\n  \"packages\": {\n    \"\": {\n      \"name\": \"web\",\n      \"version\": \"1.0.0\"\n    },\n    \"node_modules/dep\": {\n      \"version\": \"1.0.0\"\n    }\n  }\n}\n"
	lockfileV3b = "{\n  \"name\": \"web\",\n  \"version\": \"2.0.0\",\n  \"lockfileVersion\": 3,\n  \"packages\": {\n    \"\": {\n      \"name\": \"web\",\n      \"version\": \"2.0.0\"\n    },\n    \"node_modules/dep\": {\n      \"version\": \"1.0.0\"\n    }\n  }\n}\n"
	lockfileV1  = "{\n  \"name\": \"web\",\n  \"version\": \"1.0.0\",\n  \"lockfileVersion\": 1,\n  \"dependencies\": {\n    \"dep\": { \"version\": \"1.0.0\" }\n  }\n}\n"
	lockfileV1b = "{\n  \"name\": \"web\",\n  \"version\": \"2.0.0\",\n  \"lockfileVersion\": 1,\n  \"dependencies\": {\n    \"dep\": { \"version\": \"1.0.0\" }\n  }\n}\n"
)

func TestWorktreeVersionIsStagedNPM(t *testing.T) {
	const packageJSON2 = `{"name": "web", "version": "2.0.0"}`
	tests := []struct {
		name      string
		path      string
		files     map[string]string
		untouched []string
		want      []Change
	}{
		{
			name: "no lockfile", files: map[string]string{"package.json": stagedPackageJSON},
			want: []Change{{Path: "package.json", Content: packageJSON2, Exists: true, Version: "c1"}},
		},
		{
			name: "a v3 lockfile in the same commit", files: map[string]string{"package.json": stagedPackageJSON, "package-lock.json": lockfileV3},
			want: []Change{
				{Path: "package.json", Content: packageJSON2, Exists: true, Version: "c1"},
				{Path: "package-lock.json", Content: lockfileV3b, Exists: true, Version: "c1"},
			},
		},
		{
			name: "a v1 lockfile", files: map[string]string{"package.json": stagedPackageJSON, "package-lock.json": lockfileV1},
			want: []Change{
				{Path: "package.json", Content: packageJSON2, Exists: true, Version: "c1"},
				{Path: "package-lock.json", Content: lockfileV1b, Exists: true, Version: "c1"},
			},
		},
		{
			name: "a shrinkwrap", files: map[string]string{"package.json": stagedPackageJSON, "npm-shrinkwrap.json": lockfileV3},
			want: []Change{
				{Path: "package.json", Content: packageJSON2, Exists: true, Version: "c1"},
				{Path: "npm-shrinkwrap.json", Content: lockfileV3b, Exists: true, Version: "c1"},
			},
		},
		{
			name: "a lockfile and a shrinkwrap", files: map[string]string{"package.json": stagedPackageJSON, "package-lock.json": lockfileV3, "npm-shrinkwrap.json": lockfileV1},
			want: []Change{
				{Path: "package.json", Content: packageJSON2, Exists: true, Version: "c1"},
				{Path: "package-lock.json", Content: lockfileV3b, Exists: true, Version: "c1"},
				{Path: "npm-shrinkwrap.json", Content: lockfileV1b, Exists: true, Version: "c1"},
			},
		},
		{
			name: "a path in a subfolder", path: "web/package.json", files: map[string]string{"web/package.json": stagedPackageJSON, "web/package-lock.json": lockfileV3},
			untouched: []string{"package-lock.json"},
			want: []Change{
				{Path: "web/package.json", Content: packageJSON2, Exists: true, Version: "c1"},
				{Path: "web/package-lock.json", Content: lockfileV3b, Exists: true, Version: "c1"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			onBranch(fx.worktree, "develop")
			for _, p := range []string{"package.json", "package-lock.json", "npm-shrinkwrap.json", "web/package.json", "web/package-lock.json", "web/npm-shrinkwrap.json"} {
				if content, ok := tt.files[p]; ok {
					fx.host.On("Read", mock.Anything, p, "develop").Return(File{Exists: true, Content: content, Version: "c1"}, nil)
					continue
				}
				fx.host.On("Read", mock.Anything, p, "develop").Return(nil, ErrFileNotFound).Maybe()
			}

			// Act
			_, err := fx.worktree.VersionIsStaged(t.Context(), service.ManifestEcosystemNPM, tt.path, "2.0.0")

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, fx.worktree.changes)
			for _, p := range tt.untouched {
				fx.host.AssertNotCalled(t, "Read", mock.Anything, p, "develop")
			}
		})
	}
}

func TestWorktreeNPMLockfileBuildsOnWhatIsStaged(t *testing.T) {
	// Arrange
	fx := newWorktree(t)
	onBranch(fx.worktree, "develop")
	fx.worktree.changes = []Change{{Path: "package-lock.json", Content: lockfileV3, Exists: true, Version: "c0"}}
	fx.host.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: stagedPackageJSON, Version: "c1"}, nil)
	fx.host.On("Read", mock.Anything, "npm-shrinkwrap.json", "develop").Return(nil, ErrFileNotFound)

	// Act
	_, err := fx.worktree.VersionIsStaged(t.Context(), service.ManifestEcosystemNPM, "", "2.0.0")

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []Change{
		{Path: "package-lock.json", Content: lockfileV3b, Exists: true, Version: "c0"},
		{Path: "package.json", Content: `{"name": "web", "version": "2.0.0"}`, Exists: true, Version: "c1"},
	}, fx.worktree.changes)
}

func lockfileOf(content string) func() (File, error) {
	return func() (File, error) { return File{Exists: true, Content: content}, nil }
}

func TestWorktreeNPMLockfileRejections(t *testing.T) {
	tests := []struct {
		name     string
		lockfile func() (File, error)
		wantErr  error
	}{
		{name: "not JSON", lockfile: lockfileOf("{"), wantErr: errInvalidManifest},
		{name: "a root version that is not a string", lockfile: lockfileOf(`{"version": 1}`), wantErr: errInvalidManifest},
		{name: "a package root version that is not a string", lockfile: lockfileOf(`{"packages": {"": {"version": 1}}}`), wantErr: errInvalidManifest},
		{name: "a host that fails to read it", lockfile: func() (File, error) { return File{}, errBoom }, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			onBranch(fx.worktree, "develop")
			fx.host.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: stagedPackageJSON}, nil)
			file, readErr := tt.lockfile()
			fx.host.On("Read", mock.Anything, "package-lock.json", "develop").Return(file, readErr)
			fx.host.On("Read", mock.Anything, "npm-shrinkwrap.json", "develop").Return(nil, ErrFileNotFound).Maybe()

			// Act
			_, err := fx.worktree.VersionIsStaged(t.Context(), service.ManifestEcosystemNPM, "", "2.0.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, fx.worktree.changes, "package.json is not staged without its lockfile")
		})
	}
}

func TestWorktreeVersionsOfOneFileBuildOnEachOther(t *testing.T) {
	// Arrange
	fx := newWorktree(t)
	onBranch(fx.worktree, "develop")
	fx.host.On("Read", mock.Anything, "go.mod", "develop").Return(File{Exists: true, Content: "module m\n\ngo 1.22\n"}, nil).Once()

	// Act
	_, err1 := fx.worktree.VersionIsStaged(t.Context(), service.ManifestEcosystemGo, "", "1.24")
	_, err2 := fx.worktree.VersionIsStaged(t.Context(), service.ManifestEcosystemGoToolchain, "", "go1.24.2")

	// Assert
	require.NoError(t, err1)
	require.NoError(t, err2)
	assert.Equal(t, []Change{{Path: "go.mod", Content: "module m\n\ngo 1.24\n\ntoolchain go1.24.2\n", Exists: true}}, fx.worktree.changes)
}

func TestWorktreeVersionIsStagedRejections(t *testing.T) {
	tests := []struct {
		name    string
		eco     service.ManifestEcosystem
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
		wantMsg string
	}{
		{name: "no branch", eco: service.ManifestEcosystemNPM, setup: func(*Worktree, *MockBasedWorktreeHost) {}, wantErr: errNoBranch, wantMsg: "acme: no branch: the context names neither a branch nor a merge request"},
		{name: "an unknown ecosystem", eco: "gradle", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onBranch(w, "develop") }, wantErr: service.ErrUnknownEcosystem, wantMsg: `acme: unknown ecosystem: "gradle"`},
		{
			name: "the host fails to read",
			eco:  service.ManifestEcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(nil, errBoom)
			},
			wantErr: errBoom,
			wantMsg: "acme: npm package version: boom",
		},
		{
			name: "the manifest is not on the branch",
			eco:  service.ManifestEcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(nil, ErrFileNotFound)
			},
			wantErr: ErrFileNotFound,
			wantMsg: "acme: npm package version: file not found",
		},
		{
			name: "the host fails to read a companion",
			eco:  service.ManifestEcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: stagedPackageJSON}, nil)
				h.On("Read", mock.Anything, "package-lock.json", "develop").Return(nil, ErrFileNotFound)
				h.On("Read", mock.Anything, "npm-shrinkwrap.json", "develop").Return(nil, errBoom)
			},
			wantErr: errBoom,
			wantMsg: "acme: npm lockfile version: boom",
		},
		{
			name: "a shrinkwrap that is not JSON",
			eco:  service.ManifestEcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: stagedPackageJSON}, nil)
				h.On("Read", mock.Anything, "package-lock.json", "develop").Return(nil, ErrFileNotFound)
				h.On("Read", mock.Anything, "npm-shrinkwrap.json", "develop").Return(File{Exists: true, Content: "{"}, nil)
			},
			wantErr: errInvalidManifest,
			wantMsg: `acme: npm lockfile version in "npm-shrinkwrap.json": invalid manifest: npm-shrinkwrap.json is not JSON`,
		},
		{
			name: "no version",
			eco:  service.ManifestEcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: `{"name": "web"}`}, nil)
			},
			wantErr: errNoManifestVersion,
			wantMsg: `acme: npm package version in "package.json": no version declared in the manifest: package.json has no version`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			fx := newWorktree(t)
			tt.setup(fx.worktree, fx.host)

			// Act
			_, err := fx.worktree.VersionIsStaged(t.Context(), tt.eco, "", "2.0.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.EqualError(t, err, tt.wantMsg)
			assert.Empty(t, fx.worktree.changes)
		})
	}
}
