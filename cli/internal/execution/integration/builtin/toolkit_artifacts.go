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

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

var (
	errSeveralJobs = errors.New("builtin: a download or a checksum needs one job, not a matrix")
	errIntegrity   = errors.New("builtin: integrity")
)

func (t *toolkit) fetchArtifact(ctx context.Context, get workspaceFetch, a service.Artifact, alias string) (string, error) {
	if limit := t.ws.MaxSize(); limit > 0 && a.Size > limit {
		return "", fmt.Errorf("%w: artifact %s is %d bytes, more than %d", workspace.ErrTooLarge, a.Name, a.Size, limit)
	}
	verify, err := t.publishedDigestCheck(a)
	if err != nil {
		return "", err
	}
	return get(ctx, workspace.Source{Key: a.Key, Name: a.Name}, alias, t.verifyingFetch(a.Fetch, a.Name, verify))
}

// nil when the service publishes no digest.
func (t *toolkit) publishedDigestCheck(a service.Artifact) (func() (hash.Hash, []byte), error) {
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

// verify starts the check of one attempt; nil checks nothing.
func (t *toolkit) verifyingFetch(fetch workspace.FetchFunc, name string, verify func() (hash.Hash, []byte)) workspace.FetchFunc {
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

func (t *toolkit) singleArtifact(job string, artifacts []service.Artifact) (service.Artifact, error) {
	if len(artifacts) != 1 {
		return service.Artifact{}, fmt.Errorf("%w: job %q names %d", errSeveralJobs, job, len(artifacts))
	}
	return artifacts[0], nil
}

func (t *toolkit) fetchAndCheckEach(ctx context.Context, artifacts []service.Artifact, check func(path string) error) error {
	errs := make([]error, 0, len(artifacts))
	for _, a := range artifacts {
		p, err := t.fetchArtifact(ctx, t.ws.Fetch, a, "")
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

func (t *toolkit) workflowArtifact(ctx context.Context, get workspaceFetch, name, alias string) (string, error) {
	a, err := t.source.WorkflowArtifact(ctx, name)
	if err != nil {
		return "", err
	}
	return t.fetchArtifact(ctx, get, a, alias)
}

// Fetches the artifact before it looks at anything else a step names, so a failure to find it is
// the one reported.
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

func (t *toolkit) WorkflowArtifactShouldContain(ctx context.Context, name string, entries []service.EntryRow) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldContainExactly(ctx context.Context, name string, entries []service.EntryRow) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldNotContain(ctx context.Context, name string, entries []service.EntryRow) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) WorkflowArtifactShouldHaveChecksum(ctx context.Context, name string, alg service.Algorithm, digest string) error {
	return t.onWorkflowArtifact(ctx, name, func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) WorkflowArtifactShouldMatchChecksumFile(ctx context.Context, name string, sums service.FileRef) error {
	return t.onWorkflowArtifact(ctx, name, t.checksumFileCheck(ctx, sums))
}

type artifactFinder func(ctx context.Context) ([]service.Artifact, error)

func (t *toolkit) artifactAt(job, path string) artifactFinder {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifact(ctx, job, path) }
}

func (t *toolkit) artifactsOf(job string) artifactFinder {
	return func(ctx context.Context) ([]service.Artifact, error) { return t.source.JobArtifacts(ctx, job) }
}

func (t *toolkit) fetchSingleJobArtifact(ctx context.Context, get workspaceFetch, job string, find artifactFinder, alias string) (string, error) {
	artifacts, err := find(ctx)
	if err != nil {
		return "", err
	}
	a, err := t.singleArtifact(job, artifacts)
	if err != nil {
		return "", err
	}
	return t.fetchArtifact(ctx, get, a, alias)
}

func (t *toolkit) onSingleJobArtifact(ctx context.Context, job string, find artifactFinder, check func(path string) error) error {
	p, err := t.fetchSingleJobArtifact(ctx, t.ws.Fetch, job, find, "")
	if err != nil {
		return err
	}
	return check(p)
}

func (t *toolkit) onEveryJobArtifact(ctx context.Context, find artifactFinder, check func(path string) error) error {
	artifacts, err := find(ctx)
	if err != nil {
		return err
	}
	return t.fetchAndCheckEach(ctx, artifacts, check)
}

func (t *toolkit) JobArtifactIsDownloaded(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.fetchSingleJobArtifact(ctx, t.ws.Fetch, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactIsDownloadedAgain(ctx context.Context, job, path, alias string) (context.Context, error) {
	_, err := t.fetchSingleJobArtifact(ctx, t.ws.FetchAgain, job, t.artifactAt(job, path), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloaded(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.fetchSingleJobArtifact(ctx, t.ws.Fetch, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactsAreDownloadedAgain(ctx context.Context, job, alias string) (context.Context, error) {
	_, err := t.fetchSingleJobArtifact(ctx, t.ws.FetchAgain, job, t.artifactsOf(job), alias)
	return ctx, err
}

func (t *toolkit) JobArtifactShouldContain(ctx context.Context, job, path string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldContainExactly(ctx context.Context, job, path string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldNotContain(ctx context.Context, job, path string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactAt(job, path), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContain(ctx context.Context, job string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldContainExactly(ctx context.Context, job string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldContainExactly(ctx, p, entries) })
}

func (t *toolkit) JobArtifactsShouldNotContain(ctx context.Context, job string, entries []service.EntryRow) error {
	return t.onEveryJobArtifact(ctx, t.artifactsOf(job), func(p string) error { return t.archiver.ShouldNotContain(ctx, p, entries) })
}

func (t *toolkit) JobArtifactShouldHaveChecksum(ctx context.Context, job, path string, alg service.Algorithm, digest string) error {
	return t.onSingleJobArtifact(ctx, job, t.artifactAt(job, path), func(p string) error { return t.hasher.Verify(p, alg, digest) })
}

func (t *toolkit) JobArtifactShouldMatchChecksumFile(ctx context.Context, job, path string, sums service.FileRef) error {
	return t.onSingleJobArtifact(ctx, job, t.artifactAt(job, path), t.checksumFileCheck(ctx, sums))
}

func (t *toolkit) JobArtifactShouldMatchChecksumArtifact(ctx context.Context, job, path, sums string) error {
	return t.onSingleJobArtifact(ctx, job, t.artifactAt(job, path), func(p string) error {
		s, err := t.fetchSingleJobArtifact(ctx, t.ws.Fetch, job, t.artifactAt(job, sums), "")
		if err != nil {
			return err
		}
		return t.hasher.VerifyAgainstChecksumFile(p, s)
	})
}
