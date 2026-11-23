package builtin

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

func (t *toolkit) ImageShouldExist(ctx context.Context, image string) error {
	_, err := await(ctx, t.imageWait, func(ctx context.Context) (string, error) {
		return t.images.Digest(ctx, image)
	})
	return err
}

func (t *toolkit) ImageShouldNotExist(ctx context.Context, image string) error {
	digest, err := t.images.Digest(ctx, image)
	switch {
	case errors.Is(err, service.ErrNotFound):
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("%w: the image %s exists: %s", expect.ErrNotMet, image, digest)
	}
}

func (t *toolkit) ImageShouldHaveLabels(ctx context.Context, image string, labels []service.Label) error {
	got, err := t.images.Labels(ctx, image)
	if err != nil {
		return err
	}
	var failures []string
	for _, l := range labels {
		v, ok := got[l.Name]
		switch {
		case !ok:
			failures = append(failures, fmt.Sprintf("it has no label %q", l.Name))
		case v != l.Value:
			failures = append(failures, fmt.Sprintf("label %q is %q, not %q", l.Name, v, l.Value))
		}
	}
	if len(failures) > 0 {
		return fmt.Errorf("%w: the image %s %s", expect.ErrNotMet, image, strings.Join(failures, "; "))
	}
	return nil
}

func (t *toolkit) ImageShouldBeImage(ctx context.Context, image, other string) error {
	digest, err := t.images.Digest(ctx, image)
	if err != nil {
		return err
	}
	otherDigest, err := t.images.Digest(ctx, other)
	if err != nil {
		return err
	}
	if digest != otherDigest {
		return fmt.Errorf("%w: the image %s is %s, the image %s is %s", expect.ErrNotMet, image, digest, other, otherDigest)
	}
	return nil
}

func (t *toolkit) ImageDigestIsSaved(ctx context.Context, image, key string) (context.Context, error) {
	digest, err := t.images.Digest(ctx, image)
	if err != nil {
		return ctx, err
	}
	return ctx, t.values.Set(key, digest)
}
