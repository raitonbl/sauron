package builtin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/workspace"
)

func TestToolkitWorkflowArtifacts(t *testing.T) {
	entries := []service.EntryRow{{SHA256: "abc"}}
	report := artifact("github:artifact/7", "report.zip", "zip")
	sum := sha256.Sum256([]byte("zip"))
	digest := "sha256:" + hex.EncodeToString(sum[:])
	reportArtifact := func(times int) func(m toolkitMocks, s *runtime.State) {
		return func(m toolkitMocks, _ *runtime.State) {
			m.source.On("WorkflowArtifact", mock.Anything, "report").Return(report, nil).Times(times)
		}
	}
	runToolkitCases(t, []toolkitCase{
		{
			name:  "downloaded as its alias, and fetched once for every later use",
			setup: reportArtifact(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report"); err != nil {
					return err
				}
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "again")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				hasFile(named("report"), at("1", "report.zip"), "zip")(t, s)
				hasFile(named("again"), at("1", "report.zip"), "zip")(t, s)
			},
		},
		{
			name:  "downloaded again into a new file",
			setup: reportArtifact(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report"); err != nil {
					return err
				}
				_, err := tk.WorkflowArtifactIsDownloadedAgain(ctx, "report", "report")
				return err
			},
			check: hasFile(named("report"), at("2", "report.zip"), "zip"),
		},
		{
			name:    "an artifact over the size limit is refused before it is fetched",
			maxSize: 10,
			setup: func(m toolkitMocks, _ *runtime.State) {
				big := service.Artifact{Key: "github:artifact/7", Name: "report.zip", Size: 11, Fetch: func(context.Context, io.Writer) error {
					panic("fetched")
				}}
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(big, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: workspace.ErrTooLarge,
			wantMsg: "workspace: over the size limit: artifact report.zip is 11 bytes, more than 10",
		},
		{
			name: "an artifact whose digest matches",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = digest
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			check: hasFile(named("report"), at("1", "report.zip"), "zip"),
		},
		{
			name: "an artifact whose digest differs is not kept",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = "sha256:" + hex.EncodeToString(make([]byte, 32))
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errIntegrity,
			wantMsg: "workspace: fetch report.zip: attempt 1 of 1: builtin: integrity: report.zip: the digest is " + hex.EncodeToString(sum[:]) + ", the source says " + hex.EncodeToString(make([]byte, 32)),
			check:   noFile("report"),
		},
		{
			name: "an artifact whose digest is not sha256",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = "md5:abc"
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errIntegrity,
			wantMsg: `builtin: integrity: report.zip: "md5:abc" is not sha256:<hex>`,
		},
		{
			name: "an artifact whose sha256 is not hex",
			setup: func(m toolkitMocks, _ *runtime.State) {
				a := report
				a.Digest = "sha256:xyz"
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(a, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errIntegrity,
			wantMsg: `builtin: integrity: report.zip: "sha256:xyz" is not sha256:<hex>`,
		},
		{
			name: "an artifact the engine cannot find",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.WorkflowArtifactIsDownloaded(ctx, "report", "report")
				return err
			},
			wantErr: errBoom,
		},
		{
			name: "entries the artifact has",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetchedFilePath(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldContain(ctx, "report", entries)
			},
		},
		{
			name: "the entries the artifact has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetchedFilePath(s, "1", "report.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldContainExactly(ctx, "report", entries)
			},
		},
		{
			name: "entries the artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetchedFilePath(s, "1", "report.zip"), entries).Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldNotContain(ctx, "report", entries)
			},
			wantErr: expect.ErrNotMet,
		},
		{
			name: "the artifact's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.hasher.On("Verify", fetchedFilePath(s, "1", "report.zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldHaveChecksum(ctx, "report", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name: "the artifact against a checksum file",
			setup: func(m toolkitMocks, s *runtime.State) {
				reportArtifact(1)(m, s)
				m.hasher.On("VerifyAgainstChecksumFile", fetchedFilePath(s, "1", "report.zip"), scenarioFile(s, "sums", "abc  report.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldMatchChecksumFile(ctx, "report", service.FileRef{Alias: "sums"})
			},
		},
		{
			name:  "a checksum file the scenario has not named",
			setup: reportArtifact(1),
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldMatchChecksumFile(ctx, "report", service.FileRef{Alias: "sums"})
			},
			wantErr: step.ErrNoFile,
		},
		{
			name: "an artifact the engine cannot find is reported before a checksum file the scenario has not named",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("WorkflowArtifact", mock.Anything, "report").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.WorkflowArtifactShouldMatchChecksumFile(ctx, "report", service.FileRef{Alias: "sums"})
			},
			wantErr: errBoom,
			wantMsg: "boom",
		},
	})
}

func TestToolkitJobArtifacts(t *testing.T) {
	entries := []service.EntryRow{{SHA256: "abc"}}
	amd64 := artifact("gitlab:job/1/dist/app.zip", "app.zip", "amd64")
	arm64 := artifact("gitlab:job/2/dist/app.zip", "app.zip", "arm64")
	archive := artifact("gitlab:job/1", "artifacts.zip", "zip")
	one := func(m toolkitMocks, _ *runtime.State) {
		m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64}, nil).Once()
	}
	matrix := func(m toolkitMocks, _ *runtime.State) {
		m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64, arm64}, nil).Once()
	}
	whole := func(times int) func(m toolkitMocks, _ *runtime.State) {
		return func(m toolkitMocks, _ *runtime.State) {
			m.source.On("JobArtifacts", mock.Anything, "build").Return([]service.Artifact{archive}, nil).Times(times)
		}
	}
	runToolkitCases(t, []toolkitCase{
		{
			name:  "a job's artifact downloaded as its alias",
			setup: one,
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app")
				return err
			},
			check: hasFile(named("app"), at("1", "app.zip"), "amd64"),
		},
		{
			name: "a job's artifact downloaded again",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return([]service.Artifact{amd64}, nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app"); err != nil {
					return err
				}
				_, err := tk.JobArtifactIsDownloadedAgain(ctx, "build", "dist/app.zip", "app")
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "amd64"),
		},
		{
			name:  "a download needs one job, not a matrix",
			setup: matrix,
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactIsDownloaded(ctx, "build", "dist/app.zip", "app")
				return err
			},
			wantErr: errSeveralJobs,
			wantMsg: `builtin: a download or a checksum needs one job, not a matrix: job "build" names 2`,
		},
		{
			name: "an artifact the engine cannot find",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContain(ctx, "build", "dist/app.zip", entries)
			},
			wantErr: errBoom,
		},
		{
			name:  "a job's artifacts archive downloaded as its alias",
			setup: whole(1),
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.JobArtifactsAreDownloaded(ctx, "build", "artifacts")
				return err
			},
			check: hasFile(named("artifacts"), at("1", "artifacts.zip"), "zip"),
		},
		{
			name:  "a job's artifacts archive downloaded again",
			setup: whole(2),
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.JobArtifactsAreDownloaded(ctx, "build", "artifacts"); err != nil {
					return err
				}
				_, err := tk.JobArtifactsAreDownloadedAgain(ctx, "build", "artifacts")
				return err
			},
			check: hasFile(named("artifacts"), at("2", "artifacts.zip"), "zip"),
		},
		{
			name: "every matrix member's artifact is checked",
			setup: func(m toolkitMocks, s *runtime.State) {
				matrix(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetchedFilePath(s, "1", "app.zip"), entries).Return(nil).Once()
				m.archiver.On("ShouldContain", mock.Anything, fetchedFilePath(s, "2", "app.zip"), entries).Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContain(ctx, "build", "dist/app.zip", entries)
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "gitlab:job/2/dist/app.zip: expectation not met",
		},
		{
			name: "a job's artifact, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetchedFilePath(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldContainExactly(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifact must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetchedFilePath(s, "1", "app.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldNotContain(ctx, "build", "dist/app.zip", entries)
			},
		},
		{
			name: "entries a job's artifacts archive has",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContain", mock.Anything, fetchedFilePath(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldContain(ctx, "build", entries)
			},
		},
		{
			name: "the entries a job's artifacts archive has, exactly",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldContainExactly", mock.Anything, fetchedFilePath(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldContainExactly(ctx, "build", entries)
			},
		},
		{
			name: "entries a job's artifacts archive must not have",
			setup: func(m toolkitMocks, s *runtime.State) {
				whole(1)(m, s)
				m.archiver.On("ShouldNotContain", mock.Anything, fetchedFilePath(s, "1", "artifacts.zip"), entries).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactsShouldNotContain(ctx, "build", entries)
			},
		},
		{
			name: "a job's artifact's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.hasher.On("Verify", fetchedFilePath(s, "1", "app.zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldHaveChecksum(ctx, "build", "dist/app.zip", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name:  "a checksum needs one job, not a matrix",
			setup: matrix,
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldHaveChecksum(ctx, "build", "dist/app.zip", service.AlgorithmSHA256, "abc")
			},
			wantErr: errSeveralJobs,
		},
		{
			name: "a job's artifact against a checksum file",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.hasher.On("VerifyAgainstChecksumFile", fetchedFilePath(s, "1", "app.zip"), scenarioFile(s, "sums", "abc  app.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumFile(ctx, "build", "dist/app.zip", service.FileRef{Alias: "sums"})
			},
		},
		{
			name: "a job's artifact against another of its artifacts",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				sums := artifact("gitlab:job/1/dist/app.zip.sha256", "app.zip.sha256", "abc  app.zip")
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip.sha256").Return([]service.Artifact{sums}, nil).Once()
				m.hasher.On("VerifyAgainstChecksumFile", fetchedFilePath(s, "1", "app.zip"), fetchedFilePath(s, "2", "app.zip.sha256")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumArtifact(ctx, "build", "dist/app.zip", "dist/app.zip.sha256")
			},
		},
		{
			name: "a checksum artifact the engine cannot find",
			setup: func(m toolkitMocks, s *runtime.State) {
				one(m, s)
				m.source.On("JobArtifact", mock.Anything, "build", "dist/app.zip.sha256").Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.JobArtifactShouldMatchChecksumArtifact(ctx, "build", "dist/app.zip", "dist/app.zip.sha256")
			},
			wantErr: errBoom,
		},
	})
}
