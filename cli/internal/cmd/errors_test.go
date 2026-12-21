package cmd

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

func TestKindOf(t *testing.T) {
	const token = "s3cr3t-token"
	tests := []struct {
		name    string
		act     func(t *testing.T) error
		want    Kind
		wantMsg string
	}{
		{
			name:    "a flag that does not exist",
			act:     func(t *testing.T) error { return executeRoot(t, "--no-such-flag") },
			want:    KindUsage,
			wantMsg: "unknown flag: --no-such-flag",
		},
		{
			name:    "an unknown command",
			act:     func(t *testing.T) error { return executeRoot(t, "nope") },
			want:    KindUsage,
			wantMsg: `unknown command "nope"`,
		},
		{
			name:    "too few arguments",
			act:     func(t *testing.T) error { return executeRoot(t, "run") },
			want:    KindUsage,
			wantMsg: "accepts between 1 and 2 arg(s), received 0",
		},
		{
			name:    "--refresh 0",
			act:     func(t *testing.T) error { return executeRoot(t, "run", "--refresh", "0", "a", "b") },
			want:    KindUsage,
			wantMsg: errRefreshNotPositive.Error(),
		},
		{
			name: "a configuration file that does not exist",
			act: func(t *testing.T) error {
				return executeRoot(t, "check", "--config", filepath.Join(t.TempDir(), "absent.yaml"), "-d", "x")
			},
			want:    KindErrored,
			wantMsg: "config: read ",
		},
		{
			name: "an invalid project",
			act: func(t *testing.T) error {
				w := newValidWorkspace(t)
				return executeRoot(t, "check", "--config", w.cfg, "-d", w.undefinedStepFeature)
			},
			want:    KindFailed,
			wantMsg: errInvalidFeatures.Error(),
		},
		{
			name: "a failure the application masked",
			act: func(t *testing.T) error {
				t.Setenv("SAURON_REPOSITORY_TOKEN", token)
				cfg := writeConfig(t, specTokenless)
				t.Chdir(filepath.Dir(cfg))
				return executeRoot(t, "check", "--config", filepath.Base(cfg), "-d", token+"/a.feature")
			},
			want:    KindFailed,
			wantMsg: "stat ***/a.feature",
		},
		{
			name: "version on a broken writer",
			act: func(t *testing.T) error {
				_, out := io.Pipe()
				require.NoError(t, out.Close())
				root := New(build.Name, build.Version, build.Hash)
				root.SetOut(out)
				root.SetErr(io.Discard)
				root.SetArgs([]string{"version"})
				return root.ExecuteContext(t.Context())
			},
			want:    KindErrored,
			wantMsg: "print version: " + io.ErrClosedPipe.Error(),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.act(t)

			// Act
			got := KindOf(err)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.NotContains(t, err.Error(), token)
		})
	}
}

func executeRoot(t *testing.T, args ...string) error {
	t.Helper()
	return executeWithErrOut(t, New(build.Name, build.Version, build.Hash), args...).err
}

func TestMarkKeepsARefusalAFailure(t *testing.T) {
	refusal := fmt.Errorf("the run cannot start: %w", &appusecase.Error{Kind: appusecase.ErrorKindInvalid, Message: "parameters.project: does not match"})
	tests := []struct {
		name string
		err  error
		want Kind
	}{
		{name: "a refusal marked errored is a failure", err: asErrored(refusal), want: KindFailed},
		{name: "a refusal marked cancelled stays cancelled", err: asCancelled(refusal), want: KindCancelled},
		{name: "an error that is no refusal stays errored", err: asErrored(errors.New("plugin did not start")), want: KindErrored},
		{name: "the first mark wins", err: asErrored(asFailure(errors.New("invalid"))), want: KindFailed},
		{name: "the web API's refusal keeps its status's kind", err: asErrored(&client.APIError{Status: 404}), want: KindFailed},
		{name: "the web API's error keeps its status's kind", err: asErrored(&client.APIError{Status: 500}), want: KindErrored},
		{name: "nil stays nil", err: asErrored(nil), want: KindUsage},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := KindOf(tt.err)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
