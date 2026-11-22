package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/integration/service"
	"github.com/delfimarime/hecate/plugin-sdk/step"
)

const stagedPackageJSON = `{"name": "web", "version": "1.0.0"}`

// newStaterWorktree returns the Worktree of a scenario that named its project, on a
// host mock that is a WorktreeStater.
func newStaterWorktree(t *testing.T) (*Worktree, *MockBasedWorktreeStater) {
	h := &MockBasedWorktreeStater{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("Require").Return(nil).Maybe()
	return NewWorktree(h, newRepositoryState(t), WorktreeConfig{Prefix: "acme"}), h
}

func TestWorktreeFileIsStagedWith(t *testing.T) {
	tests := []struct {
		name    string
		branch  func(*Worktree)
		content step.DocString
		want    []Change
		wantErr error
	}{
		{name: "a file on the branch", branch: func(w *Worktree) { onBranch(w, "develop") }, content: step.DocString{Content: "1.0.0"}, want: staged},
		{name: "a file on the merge request's branch", branch: func(w *Worktree) { onMergeRequest(w, 4, "feature") }, content: step.DocString{Content: "1.0.0"}, want: staged},
		{name: "no branch", branch: func(*Worktree) {}, content: step.DocString{Content: "1.0.0"}, wantErr: ErrNoBranch},
		{name: "an empty doc string empties the file", branch: func(w *Worktree) { onBranch(w, "develop") }, want: []Change{{Path: "VERSION"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No host call is expected: a host that is no WorktreeStater is not asked about the file.
			w, _ := newWorktree(t)
			tt.branch(w)
			ctx := t.Context()

			// Act
			got, err := w.FileIsStagedWith(ctx, "VERSION", tt.content)

			// Assert
			assert.Equal(t, ctx, got)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, w.changes)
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
	h.On("Stat", mock.Anything, "VERSION", "develop").Return(nil, errHost)

	// Act
	_, err := w.FileIsStagedWith(t.Context(), "VERSION", step.DocString{Content: "1"})

	// Assert
	require.ErrorIs(t, err, errHost)
	assert.Empty(t, w.changes)
}

func TestWorktreeVersionIsStaged(t *testing.T) {
	tests := []struct {
		name     string
		eco      service.Ecosystem
		path     string
		readPath string
		version  string
		read     string
		want     string
	}{
		{name: "the npm package version", eco: service.EcosystemNPM, readPath: "package.json", version: "2.0.0", read: stagedPackageJSON, want: `{"name": "web", "version": "2.0.0"}`},
		{name: "the npm package version in a path", eco: service.EcosystemNPM, path: "web/package.json", readPath: "web/package.json", version: "2.0.0", read: stagedPackageJSON, want: `{"name": "web", "version": "2.0.0"}`},
		{name: "the maven project version", eco: service.EcosystemMaven, readPath: "pom.xml", version: "2.0.0", read: "<project><version>1.0.0</version></project>", want: "<project><version>2.0.0</version></project>"},
		{name: "the maven project version in a path", eco: service.EcosystemMaven, path: "core/pom.xml", readPath: "core/pom.xml", version: "2.0.0", read: "<project><version>1.0.0</version></project>", want: "<project><version>2.0.0</version></project>"},
		{name: "the go version", eco: service.EcosystemGo, readPath: "go.mod", version: "1.24", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.24\n"},
		{name: "the go version in a path", eco: service.EcosystemGo, path: "api/go.mod", readPath: "api/go.mod", version: "1.24", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.24\n"},
		{name: "the go toolchain", eco: service.EcosystemGoToolchain, readPath: "go.mod", version: "go1.24.2", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n"},
		{name: "the go toolchain in a path", eco: service.EcosystemGoToolchain, path: "api/go.mod", readPath: "api/go.mod", version: "go1.24.2", read: "module m\n\ngo 1.22\n", want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			onBranch(w, "develop")
			h.On("Read", mock.Anything, tt.readPath, "develop").Return(File{Exists: true, Content: tt.read, Version: "c1"}, nil)
			ctx := t.Context()

			// Act
			got, err := w.VersionIsStaged(ctx, tt.eco, tt.path, tt.version)

			// Assert
			assert.Equal(t, ctx, got)
			require.NoError(t, err)
			assert.Equal(t, []Change{{Path: tt.readPath, Content: tt.want, Exists: true, Version: "c1"}}, w.changes)
		})
	}
}

func TestWorktreeVersionsOfOneFileBuildOnEachOther(t *testing.T) {
	// Arrange
	w, h := newWorktree(t)
	onBranch(w, "develop")
	h.On("Read", mock.Anything, "go.mod", "develop").Return(File{Exists: true, Content: "module m\n\ngo 1.22\n"}, nil).Once()

	// Act
	_, err1 := w.VersionIsStaged(t.Context(), service.EcosystemGo, "", "1.24")
	_, err2 := w.VersionIsStaged(t.Context(), service.EcosystemGoToolchain, "", "go1.24.2")

	// Assert
	require.NoError(t, err1)
	require.NoError(t, err2)
	assert.Equal(t, []Change{{Path: "go.mod", Content: "module m\n\ngo 1.24\n\ntoolchain go1.24.2\n", Exists: true}}, w.changes)
}

func TestWorktreeVersionIsStagedRejections(t *testing.T) {
	tests := []struct {
		name    string
		eco     service.Ecosystem
		setup   func(*Worktree, *MockBasedWorktreeHost)
		wantErr error
	}{
		{name: "no branch", eco: service.EcosystemNPM, setup: func(*Worktree, *MockBasedWorktreeHost) {}, wantErr: ErrNoBranch},
		{name: "an unknown ecosystem", eco: "gradle", setup: func(w *Worktree, _ *MockBasedWorktreeHost) { onBranch(w, "develop") }, wantErr: errUnknownEcosystem},
		{
			name: "the host fails to read",
			eco:  service.EcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(nil, errHost)
			},
			wantErr: errHost,
		},
		{
			name: "no version",
			eco:  service.EcosystemNPM,
			setup: func(w *Worktree, h *MockBasedWorktreeHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: `{"name": "web"}`}, nil)
			},
			wantErr: ErrNoManifestVersion,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)

			// Act
			_, err := w.VersionIsStaged(t.Context(), tt.eco, "", "2.0.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, w.changes)
		})
	}
}
