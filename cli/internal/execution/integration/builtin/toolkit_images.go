package builtin

import (
	"context"
	"fmt"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

func (t *toolkit) ImageShouldExist(ctx context.Context, image string) error {
	_, err := await(ctx, t.poll, t.imagePullWait, func(ctx context.Context) (string, error) {
		return t.images.Digest(ctx, image)
	})
	return err
}

func (t *toolkit) ImageShouldNotExist(ctx context.Context, image string) error {
	digest, err := t.images.Digest(ctx, image)
	return expectNotFound(digest, err, func(digest string) string {
		return fmt.Sprintf("the image %s exists: %s", image, digest)
	})
}

func (t *toolkit) ImageShouldHaveLabels(ctx context.Context, image string, labels []service.Label) error {
	got, err := t.images.Labels(ctx, image)
	if err != nil {
		return err
	}
	var expected, actual, failures []string
	for _, l := range labels {
		v, ok := got[l.Name]
		switch {
		case !ok:
			expected, actual = append(expected, fmt.Sprintf("%s=%s", l.Name, l.Value)), append(actual, "no label "+l.Name)
			failures = append(failures, fmt.Sprintf("it has no label %q", l.Name))
		case v != l.Value:
			expected, actual = append(expected, fmt.Sprintf("%s=%s", l.Name, l.Value)), append(actual, fmt.Sprintf("%s=%s", l.Name, v))
			failures = append(failures, fmt.Sprintf("label %q is %q, not %q", l.Name, v, l.Value))
		}
	}
	if len(failures) > 0 {
		return &step.MismatchError{
			Expected: strings.Join(expected, ", "), Actual: strings.Join(actual, ", "),
			Err: fmt.Errorf("%w: the image %s %s", expect.ErrNotMet, image, strings.Join(failures, "; ")),
		}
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
		return &step.MismatchError{Expected: otherDigest, Actual: digest, Err: fmt.Errorf("%w: the image %s is %s, the image %s is %s", expect.ErrNotMet, image, digest, other, otherDigest)}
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
