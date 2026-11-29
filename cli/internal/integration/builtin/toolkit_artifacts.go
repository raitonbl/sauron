package builtin

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/integration/service"
	"github.com/raitonbl/sauron/cli/internal/integration/service/workspace"
)

var (
	errSeveralJobs = errors.New("builtin: a download or a checksum needs one job, not a matrix")
	errIntegrity   = errors.New("builtin: integrity")
)

// fetch refuses an artifact the service says is too large before fetching it, and checks
// the digest the service publishes on each attempt.
func (t *toolkit) fetch(ctx context.Context, get fetchFile, a service.Artifact, alias string) (string, error) {
	if limit := t.ws.MaxSize(); limit > 0 && a.Size > limit {
		return "", fmt.Errorf("%w: artifact %s is %d bytes, more than %d", workspace.ErrTooLarge, a.Name, a.Size, limit)
	}
	verify, err := t.sha256Verify(a)
	if err != nil {
		return "", err
	}
	return get(ctx, workspace.Source{Key: a.Key, Name: a.Name}, alias, t.verified(a.Fetch, a.Name, verify))
}

// sha256Verify is the check of the digest the service publishes for a, nil when it does not.
func (t *toolkit) sha256Verify(a service.Artifact) (func() (hash.Hash, []byte), error) {
	if a.Digest == "" {
		return nil, nil
	}
	alg, digest, ok := strings.Cut(a.Digest, ":")
	want, err := hex.DecodeString(digest)
	if !ok || alg != string(service.AlgorithmSHA256) || err != nil {
		return nil, fmt.Errorf("%w: %s: %q is not sha256:<hex>", errIntegrity, a.Name, a.Digest)
	}
	return func() (hash.Hash, []byte) { return service.AlgorithmSHA256.New(), want }, nil
}

// verified checks what fetch writes against verify, which starts the check of one attempt:
// the bytes go to its hash, whose sum must be want. A nil verify checks nothing.
func (t *toolkit) verified(fetch workspace.FetchFunc, name string, verify func() (hash.Hash, []byte)) workspace.FetchFunc {
	if verify == nil {
		return fetch
	}
	return func(ctx context.Context, w io.Writer) error {
		h, want := verify()
		if err := fetch(ctx, io.MultiWriter(w, h)); err != nil {
			return err
		}
		if got := h.Sum(nil); !bytes.Equal(got, want) {
			return fmt.Errorf("%w: %s: the digest is %s, the source says %s", errIntegrity, name, hex.EncodeToString(got), hex.EncodeToString(want))
		}
		return nil
	}
}

func (t *toolkit) single(job string, artifacts []service.Artifact) (service.Artifact, error) {
	if len(artifacts) != 1 {
		return service.Artifact{}, fmt.Errorf("%w: job %q names %d", errSeveralJobs, job, len(artifacts))
	}
	return artifacts[0], nil
}

// each fetches every artifact and checks it, naming the artifact that fails when there
// are several.
func (t *toolkit) each(ctx context.Context, artifacts []service.Artifact, check func(path string) error) error {
	errs := make([]error, 0, len(artifacts))
	for _, a := range artifacts {
		p, err := t.fetch(ctx, t.ws.Fetch, a, "")
		if err == nil {
			err = check(p)
		}
		if err != nil && len(artifacts) > 1 {
			err = fmt.Errorf("%s: %w", a.Key, err)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (t *toolkit) workflowArtifact(ctx context.Context, get fetchFile, name, alias string) (string, error) {
	a, err := t.source.WorkflowArtifact(ctx, name)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, get, a, alias)
}

// onWorkflowArtifact fetches the artifact before it looks at anything else a step names,
// so a failure to find it is the one reported.
func (t *toolkit) onWorkflowArtifact(ctx context.Context, name string, check func(path string) error) error {
	p, err := t.workflowArtifact(ctx, t.ws.Fetch, name, "")
	if err != nil {
		return err
	}
	return check(p)
}

func (t *toolkit) WorkflowArtifactIsDownloaded(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, t.ws.Fetch, name, alias)
	return ctx, err
}

func (t *toolkit) WorkflowArtifactIsDownloadedAgain(ctx context.Context, name, alias string) (context.Context, error) {
	_, err := t.workflowArtifact(ctx, t.ws.FetchAgain, name, alias)
	return ctx, err
}

func (t *toolkit) WorkflowArtifactShouldContain(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []service.Entry) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg service.Algorithm, digest string) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums service.FileRef) error {
	return t.onWorkflowArtifact(ctx, name, t.againstSums(ctx, sums))
}

// findArtifacts is how a source finds the artifacts of the jobs a step names.
type findArtifacts func(ctx context.Context) ([]service.Artifact, error)

func (t *toolkit) artifactAt(job, path string) findArtifacts {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifact(ctx, job, path) }
}

func (t *toolkit) artifactsOf(job string) findArtifacts {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifacts(ctx, job) }
}

// one fetches the single artifact of the job, which a matrix of several refuses.
func (t *toolkit) one(ctx context.Context, get fetchFile, job string, find findArtifacts, alias string) (string, error) {
	artifacts, err := find(ctx)
	if err != nil {
		return "", err
	}
	a, err := t.single(job, artifacts)
	if err != nil {
		return "", err
	}
	return t.fetch(ctx, get, a, alias)
}

// onOne is onWorkflowArtifact for the single artifact of a job.
func (t *toolkit) onOne(ctx context.Context, job string, find findArtifacts, check func(path string) error) error {
	p, err := t.one(ctx, t.ws.Fetch, job, find, "")
	if err != nil {
		return err
	}
	return check(p)
}

// every checks each artifact of the job, so a matrix is checked member by member.
func (t *toolkit) every(ctx context.Context, find findArtifacts, check func(path string) error) error {
	artifacts, err := find(ctx)
	if err != nil {
		return err
	}
	return t.each(ctx, artifacts, check)
}

func (t *toolkit) JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.Fetch, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.FetchAgain, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.Fetch, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.one(ctx, t.ws.FetchAgain, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactShouldContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []service.Entry) error {
	return t.every(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldNotContain(ctx context.Context, job string, entries []service.Entry) error {
	return t.every(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg service.Algorithm, digest string) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums service.FileRef) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), t.againstSums(ctx, sums))
}

func (t *toolkit) JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error {
	return t.onOne(ctx, job, t.artifactAt(job, path), func(p string) error {
		s, err := t.one(ctx, t.ws.Fetch, job, t.artifactAt(job, sums), "")
		if err != nil {
			return err
		}
		return t.hasher.VerifyFile(p, s)
	})
}
