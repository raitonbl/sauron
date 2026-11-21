package gitlab

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/cucumber/godog"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/delfimarime/hecate/cli/pkg/sdk/plugin/manifest"
)

// The staging sentences read the files they change from the branch the scenario works
// on, or from its base while that branch is new, so the context must name the branch
// first. Each change is decided when it is staged: a file that exists is updated, with
// the commit it was last changed in, so GitLab rejects the commit if someone changes
// the file in between; a file that does not is created. A second change to the same
// file builds on the first.

// FileIsStagedWith implements `Given the file {{.path}} is staged with:`: the commit
// creates the file or replaces its whole content.
func (a *GitlabAPI) FileIsStagedWith(ctx context.Context, path string, content *godog.DocString) (context.Context, error) {
	if content == nil {
		return ctx, fmt.Errorf("gitlab: file %q: a doc string with its content is required", path)
	}
	ref, err := a.stagingRef()
	if err != nil {
		return ctx, err
	}
	change := a.state.staged(path)
	if change == nil {
		if change, err = a.fileChange(ctx, path, ref); err != nil {
			return ctx, err
		}
	}
	change.Content = gl.Ptr(content.Content)
	a.state.withCommit(change)
	return ctx, nil
}

// NpmPackageVersionIsStagedAs implements `Given the npm package version is staged as
// {{.version}}`, in the root package.json.
func (a *GitlabAPI) NpmPackageVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.NpmVersion, manifest.NpmVersion.Path, version)
}

// NpmPackageVersionInIsStagedAs implements `Given the npm package version in {{.path}}
// is staged as {{.version}}`.
func (a *GitlabAPI) NpmPackageVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.NpmVersion, path, version)
}

// MavenProjectVersionIsStagedAs implements `Given the maven project version is staged
// as {{.version}}`, in the root pom.xml.
func (a *GitlabAPI) MavenProjectVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.MavenVersion, manifest.MavenVersion.Path, version)
}

// MavenProjectVersionInIsStagedAs implements `Given the maven project version in
// {{.path}} is staged as {{.version}}`.
func (a *GitlabAPI) MavenProjectVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.MavenVersion, path, version)
}

// GoVersionIsStagedAs implements `Given the go version is staged as {{.version}}`, in
// the root go.mod.
func (a *GitlabAPI) GoVersionIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.GoVersion, manifest.GoVersion.Path, version)
}

// GoVersionInIsStagedAs implements `Given the go version in {{.path}} is staged as
// {{.version}}`.
func (a *GitlabAPI) GoVersionInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.GoVersion, path, version)
}

// GoToolchainIsStagedAs implements `Given the go toolchain is staged as {{.version}}`,
// in the root go.mod.
func (a *GitlabAPI) GoToolchainIsStagedAs(ctx context.Context, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.GoToolchain, manifest.GoToolchain.Path, version)
}

// GoToolchainInIsStagedAs implements `Given the go toolchain in {{.path}} is staged as
// {{.version}}`.
func (a *GitlabAPI) GoToolchainInIsStagedAs(ctx context.Context, path, version string) (context.Context, error) {
	return ctx, a.stageVersion(ctx, manifest.GoToolchain, path, version)
}

// stageVersion stages the manifest at path with its version set by e. The manifest
// must exist: it is read as staged, or else from the branch.
func (a *GitlabAPI) stageVersion(ctx context.Context, e manifest.Editor, path, version string) error {
	ref, err := a.stagingRef()
	if err != nil {
		return err
	}
	change := a.state.staged(path)
	if change == nil {
		if change, err = a.manifestChange(ctx, path, ref); err != nil {
			return fmt.Errorf("gitlab: %s: %w", e.Name, err)
		}
	}
	edited, err := e.Edit([]byte(*change.Content), version)
	if err != nil {
		return fmt.Errorf("gitlab: %s in %q: %w", e.Name, path, err)
	}
	change.Content = gl.Ptr(string(edited))
	a.state.withCommit(change)
	return nil
}

// stagingRef is the ref staged files are read from.
func (a *GitlabAPI) stagingRef() (string, error) {
	if a.state.project == nil {
		return "", ErrNoProject
	}
	b, err := a.workingBranch()
	if err != nil {
		return "", err
	}
	return b.readRef(), nil
}

// fileChange returns the change that writes path on ref: an update when the file
// exists, a creation when it does not. Its content is left to the caller.
func (a *GitlabAPI) fileChange(ctx context.Context, path, ref string) (*gl.CommitActionOptions, error) {
	f, _, err := a.client.RepositoryFiles.GetFileMetaData(a.state.project.ID, path, &gl.GetFileMetaDataOptions{Ref: gl.Ptr(ref)}, gl.WithContext(ctx))
	switch {
	case errors.Is(err, gl.ErrNotFound):
		return &gl.CommitActionOptions{Action: gl.Ptr(gl.FileCreate), FilePath: gl.Ptr(path)}, nil
	case err != nil:
		return nil, fmt.Errorf("gitlab: file %q on %q: %w", path, ref, err)
	default:
		return update(path, f), nil
	}
}

// manifestChange returns the update of the file at path on ref, with its current
// content.
func (a *GitlabAPI) manifestChange(ctx context.Context, path, ref string) (*gl.CommitActionOptions, error) {
	f, _, err := a.client.RepositoryFiles.GetFile(a.state.project.ID, path, &gl.GetFileOptions{Ref: gl.Ptr(ref)}, gl.WithContext(ctx))
	if err != nil {
		return nil, fmt.Errorf("file %q on %q: %w", path, ref, err)
	}
	content := []byte(f.Content)
	if f.Encoding == "base64" {
		if content, err = base64.StdEncoding.DecodeString(f.Content); err != nil {
			return nil, fmt.Errorf("file %q on %q: %w", path, ref, err)
		}
	}
	change := update(path, f)
	change.Content = gl.Ptr(string(content))
	return change, nil
}

// update is the change that updates path, guarded by the commit f was last changed in.
func update(path string, f *gl.File) *gl.CommitActionOptions {
	change := &gl.CommitActionOptions{Action: gl.Ptr(gl.FileUpdate), FilePath: gl.Ptr(path)}
	if f.LastCommitID != "" {
		change.LastCommitID = gl.Ptr(f.LastCommitID)
	}
	return change
}
