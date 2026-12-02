package builtin

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/pkg/watch"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

const (
	appImage    = "registry.local/app:1.0.0"
	latestImage = "registry.local/app:latest"
	appDigest   = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	otherDigest = "sha256:2222222222222222222222222222222222222222222222222222222222222222"
)

var errNoImage = fmt.Errorf("image: %q: %w", appImage, service.ErrNotFound)

func TestToolkitImages(t *testing.T) {
	runToolkitCases(t, []toolkitCase{
		{
			name: "an image the registry has",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldExist(ctx, appImage) },
		},
		{
			name:     "an image waited for while the registry does not have it",
			pullWait: 2 * time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errNoImage).Once()
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldExist(ctx, appImage) },
		},
		{
			name: "no pull_wait checks once",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errNoImage).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldExist(ctx, appImage) },
			wantErr: service.ErrNotFound,
		},
		{
			name:     "an image still missing when pull_wait ends",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errNoImage)
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldExist(ctx, appImage) },
			wantErr: watch.ErrExpired,
			wantMsg: `image: "registry.local/app:1.0.0": service: not found: watch: expired: context deadline exceeded`,
		},
		{
			name:     "no image, checked once",
			pullWait: time.Minute,
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errNoImage).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldNotExist(ctx, appImage) },
		},
		{
			name: "an image that should not exist",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldNotExist(ctx, appImage) },
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the image " + appImage + " exists: " + appDigest,
		},
		{
			name: "absence fails on another error",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errBoom).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldNotExist(ctx, appImage) },
			wantErr: errBoom,
		},
		{
			name: "an image with the labels",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Labels", mock.Anything, appImage).Return(map[string]string{"version": "1.0.0", "vendor": "example"}, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ImageShouldHaveLabels(ctx, appImage, []service.Label{{Name: "version", Value: "1.0.0"}})
			},
		},
		{
			name: "an image whose labels differ, every difference named",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Labels", mock.Anything, appImage).Return(map[string]string{"version": "0.9.0"}, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ImageShouldHaveLabels(ctx, appImage, []service.Label{{Name: "version", Value: "1.0.0"}, {Name: "vendor", Value: "example"}})
			},
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the image " + appImage + ` label "version" is "0.9.0", not "1.0.0"; it has no label "vendor"`,
		},
		{
			name: "labels that cannot be read",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Labels", mock.Anything, appImage).Return(nil, errBoom).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				return tk.ImageShouldHaveLabels(ctx, appImage, []service.Label{{Name: "version", Value: "1.0.0"}})
			},
			wantErr: errBoom,
		},
		{
			name: "two references to the same image",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
				m.images.On("Digest", mock.Anything, latestImage).Return(appDigest, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldBeImage(ctx, appImage, latestImage) },
		},
		{
			name: "two references to different images",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
				m.images.On("Digest", mock.Anything, latestImage).Return(otherDigest, nil).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldBeImage(ctx, appImage, latestImage) },
			wantErr: expect.ErrNotMet,
			wantMsg: "expectation not met: the image " + appImage + " is " + appDigest + ", the image " + latestImage + " is " + otherDigest,
		},
		{
			name: "the other reference cannot be read",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
				m.images.On("Digest", mock.Anything, latestImage).Return("", errBoom).Once()
			},
			act:     func(ctx context.Context, tk *toolkit) error { return tk.ImageShouldBeImage(ctx, appImage, latestImage) },
			wantErr: errBoom,
		},
		{
			name: "the digest saved as a value",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return(appDigest, nil).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ImageDigestIsSaved(ctx, appImage, "digest")
				return err
			},
			check: func(t *testing.T, s *runtime.State) {
				var got string
				require.NoError(t, s.Get("digest", &got))
				assert.Equal(t, appDigest, got)
			},
		},
		{
			name: "a digest that cannot be read saves nothing",
			setup: func(m toolkitMocks, _ *runtime.State) {
				m.images.On("Digest", mock.Anything, appImage).Return("", errNoImage).Once()
			},
			act: func(ctx context.Context, tk *toolkit) error {
				_, err := tk.ImageDigestIsSaved(ctx, appImage, "digest")
				return err
			},
			wantErr: service.ErrNotFound,
		},
	})
}
