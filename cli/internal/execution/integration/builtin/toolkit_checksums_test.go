package builtin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

func TestToolkitChecksum(t *testing.T) {
	runToolkitCases(t, []toolkitCase{
		{
			name: "a file's checksum",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Verify", scenarioFile(s, "app", "zip"), service.AlgorithmSHA256, "abc").Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmSHA256, "abc")
			},
		},
		{
			name: "a checksum that differs",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Verify", scenarioFile(s, "app", "zip"), service.AlgorithmMD5, "abc").Return(expect.ErrNotMet).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmMD5, "abc")
			},
			wantErr: expect.ErrNotMet,
		},
		{
			name: "a file the scenario has not named",
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldHaveChecksum(ctx, "app", service.AlgorithmSHA256, "abc")
			},
			wantErr: step.ErrNoFile,
		},
		{
			name: "a checksum file named by its alias",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("VerifyAgainstChecksumFile", scenarioFile(s, "app", "zip"), scenarioFile(s, "sums", "abc  app.zip")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{Alias: "sums"})
			},
		},
		{
			name: "a checksum file named by its URL, downloaded",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL+".sha256", []service.Header(nil), mock.Anything).Run(writesToArg("abc", 3)).Return(nil).Once()
				m.hasher.On("VerifyAgainstChecksumFile", scenarioFile(s, "app", "zip"), fetchedFilePath(s, "1", "app.zip.sha256")).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{URL: appURL + ".sha256"})
			},
		},
		{
			name: "a checksum file the scenario has not named",
			setup: func(_ toolkitMocks, s *runtime.State) {
				scenarioFile(s, "app", "zip")
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.FileShouldMatchChecksumFile(ctx, "app", service.FileRef{Alias: "sums"})
			},
			wantErr: step.ErrNoFile,
		},
		{
			name: "a checksum saved as a value",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Sum", scenarioFile(s, "app", "zip"), service.AlgorithmSHA512).Return("abc", nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ChecksumIsSaved(ctx, service.AlgorithmSHA512, "app", "digest")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				var got string
				require.NoError(t, s.Get("digest", &got))
				assert.Equal(t, "abc", got)
			},
		},
		{
			name: "a checksum that cannot be taken",
			setup: func(m toolkitMocks, s *runtime.State) {
				m.hasher.On("Sum", scenarioFile(s, "app", "zip"), service.AlgorithmSHA1).Return("", errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ChecksumIsSaved(ctx, service.AlgorithmSHA1, "app", "digest")
				return err
			},
			wantErr: errBoom,
		},
	})
}
