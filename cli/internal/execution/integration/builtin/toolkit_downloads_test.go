package builtin

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestToolkitDownloader(t *testing.T) {
	runToolkitCases(t, []toolkitCase{
		{
			name: "downloaded as its alias, once for the same URL and headers in any order",
			setup: func(m toolkitMocks, _ *runtime.State) {
				headers := []service.Header{{Name: "Accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}}
				m.downloader.On("Download", mock.Anything, appURL, headers, mock.Anything).Run(writesToArg("zip", 3)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "application/zip"}, {Name: "X-Trace", Value: "1"}}); err != nil {
					return err
				}
				_, err := tk.FileIsDownloaded(ctx, appURL, "same", []service.Header{{Name: "x-trace", Value: "1"}, {Name: "accept", Value: "application/zip"}})
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				hasFile(named("app"), at("1", "app.zip"), "zip")(t, s)
				hasFile(named("same"), at("1", "app.zip"), "zip")(t, s)
			},
		},
		{
			name: "again downloads into a new file",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, []service.Header(nil), mock.Anything).Run(writesToArg("zip", 3)).Return(nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", nil); err != nil {
					return err
				}
				_, err := tk.FileIsDownloadedAgain(ctx, appURL, "app", nil)
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "zip"),
		},
		{
			name: "other headers are another download",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, mock.Anything, mock.Anything).Run(writesToArg("zip", 3)).Return(nil).Twice()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				if _, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "a"}}); err != nil {
					return err
				}
				_, err := tk.FileIsDownloaded(ctx, appURL, "app", []service.Header{{Name: "Accept", Value: "b"}})
				return err
			},
			check: hasFile(named("app"), at("2", "app.zip"), "zip"),
		},
		{
			name: "a URL with no path is a file all the same",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, "https://nexus.local", mock.Anything, mock.Anything).Run(writesToArg("x", 3)).Return(nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.FileIsDownloaded(ctx, "https://nexus.local", "root", nil)
				return err
			},
			check: hasFile(named("root"), at("1", "file"), "x"),
		},
		{
			name: "a failed download names nothing",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.downloader.On("Download", mock.Anything, appURL, mock.Anything, mock.Anything).Return(errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.FileIsDownloaded(ctx, appURL, "app", nil)
				return err
			},
			wantErr: errBoom,
			check:   noFile("app"),
		},
	})
}
