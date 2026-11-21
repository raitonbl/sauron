package worktree

import (
	"context"
	"testing"

	"github.com/cucumber/godog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
	"github.com/delfimarime/hecate/cli/pkg/sdk/workflow"
)

const packageJSON = `{"name": "web", "version": "1.0.0"}`

// newStaterWorktree returns the Worktree of a scenario that named its project, on a
// host mock that is a Stater.
func newStaterWorktree(t *testing.T) (*Worktree, *MockBasedStater) {
	h := &MockBasedStater{}
	h.Test(t)
	t.Cleanup(func() { h.AssertExpectations(t) })
	h.On("Require").Return(nil).Maybe()
	return New(h, workflow.NewState(), Config{Prefix: "acme"}), h
}

func TestWorktreeFileIsStagedWith(t *testing.T) {
	tests := []struct {
		name    string
		branch  func(*Worktree)
		content *godog.DocString
		want    []Change
		wantErr error
	}{
		{name: "a file on the branch", branch: func(w *Worktree) { onBranch(w, "develop") }, content: &godog.DocString{Content: "1.0.0"}, want: staged},
		{name: "a file on the merge request's branch", branch: func(w *Worktree) { onMergeRequest(w, 4, "feature") }, content: &godog.DocString{Content: "1.0.0"}, want: staged},
		{name: "no branch", branch: func(*Worktree) {}, content: &godog.DocString{Content: "1.0.0"}, wantErr: ErrNoBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			// No host call is expected: a host that is no Stater is not asked about the file.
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

func TestWorktreeFileIsStagedWithNeedsContent(t *testing.T) {
	// Arrange
	w, _ := newWorktree(t)
	onBranch(w, "develop")

	// Act
	_, err := w.FileIsStagedWith(t.Context(), "VERSION", nil)

	// Assert
	require.ErrorContains(t, err, "acme: file \"VERSION\": a doc string with its content is required")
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
			_, err1 := w.FileIsStagedWith(t.Context(), "VERSION", &godog.DocString{Content: "1"})
			_, err2 := w.FileIsStagedWith(t.Context(), "VERSION", &godog.DocString{Content: "2"})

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
	_, err := w.FileIsStagedWith(t.Context(), "VERSION", &godog.DocString{Content: "1"})

	// Assert
	require.ErrorIs(t, err, errHost)
	assert.Empty(t, w.changes)
}

func TestWorktreeVersionIsStagedAs(t *testing.T) {
	tests := []struct {
		name  string
		path  string
		stage func(context.Context, *Worktree) error
		read  string
		want  string
	}{
		{
			name: "the npm package version",
			path: "package.json",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.NpmPackageVersionIsStagedAs(ctx, "2.0.0")
				return err
			},
			read: packageJSON,
			want: `{"name": "web", "version": "2.0.0"}`,
		},
		{
			name: "the npm package version in a path",
			path: "web/package.json",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.NpmPackageVersionInIsStagedAs(ctx, "web/package.json", "2.0.0")
				return err
			},
			read: packageJSON,
			want: `{"name": "web", "version": "2.0.0"}`,
		},
		{
			name: "the maven project version",
			path: "pom.xml",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.MavenProjectVersionIsStagedAs(ctx, "2.0.0")
				return err
			},
			read: "<project><version>1.0.0</version></project>",
			want: "<project><version>2.0.0</version></project>",
		},
		{
			name: "the maven project version in a path",
			path: "core/pom.xml",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.MavenProjectVersionInIsStagedAs(ctx, "core/pom.xml", "2.0.0")
				return err
			},
			read: "<project><version>1.0.0</version></project>",
			want: "<project><version>2.0.0</version></project>",
		},
		{
			name:  "the go version",
			path:  "go.mod",
			stage: func(ctx context.Context, w *Worktree) error { _, err := w.GoVersionIsStagedAs(ctx, "1.24"); return err },
			read:  "module m\n\ngo 1.22\n",
			want:  "module m\n\ngo 1.24\n",
		},
		{
			name: "the go version in a path",
			path: "api/go.mod",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.GoVersionInIsStagedAs(ctx, "api/go.mod", "1.24")
				return err
			},
			read: "module m\n\ngo 1.22\n",
			want: "module m\n\ngo 1.24\n",
		},
		{
			name: "the go toolchain",
			path: "go.mod",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.GoToolchainIsStagedAs(ctx, "go1.24.2")
				return err
			},
			read: "module m\n\ngo 1.22\n",
			want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n",
		},
		{
			name: "the go toolchain in a path",
			path: "api/go.mod",
			stage: func(ctx context.Context, w *Worktree) error {
				_, err := w.GoToolchainInIsStagedAs(ctx, "api/go.mod", "go1.24.2")
				return err
			},
			read: "module m\n\ngo 1.22\n",
			want: "module m\n\ngo 1.22\n\ntoolchain go1.24.2\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			onBranch(w, "develop")
			h.On("Read", mock.Anything, tt.path, "develop").Return(File{Exists: true, Content: tt.read, Version: "c1"}, nil)

			// Act
			err := tt.stage(t.Context(), w)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, []Change{{Path: tt.path, Content: tt.want, Exists: true, Version: "c1"}}, w.changes)
		})
	}
}

func TestWorktreeVersionsOfOneFileBuildOnEachOther(t *testing.T) {
	// Arrange
	w, h := newWorktree(t)
	onBranch(w, "develop")
	h.On("Read", mock.Anything, "go.mod", "develop").Return(File{Exists: true, Content: "module m\n\ngo 1.22\n"}, nil).Once()

	// Act
	_, err1 := w.GoVersionIsStagedAs(t.Context(), "1.24")
	_, err2 := w.GoToolchainIsStagedAs(t.Context(), "go1.24.2")

	// Assert
	require.NoError(t, err1)
	require.NoError(t, err2)
	assert.Equal(t, []Change{{Path: "go.mod", Content: "module m\n\ngo 1.24\n\ntoolchain go1.24.2\n", Exists: true}}, w.changes)
}

func TestWorktreeVersionIsStagedAsRejections(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*Worktree, *MockBasedHost)
		wantErr error
	}{
		{name: "no branch", setup: func(*Worktree, *MockBasedHost) {}, wantErr: ErrNoBranch},
		{
			name: "the host fails to read",
			setup: func(w *Worktree, h *MockBasedHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(nil, errHost)
			},
			wantErr: errHost,
		},
		{
			name: "no version",
			setup: func(w *Worktree, h *MockBasedHost) {
				onBranch(w, "develop")
				h.On("Read", mock.Anything, "package.json", "develop").Return(File{Exists: true, Content: `{"name": "web"}`}, nil)
			},
			wantErr: manifest.ErrNoVersion,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w, h := newWorktree(t)
			tt.setup(w, h)

			// Act
			_, err := w.NpmPackageVersionIsStagedAs(t.Context(), "2.0.0")

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Empty(t, w.changes)
		})
	}
}
