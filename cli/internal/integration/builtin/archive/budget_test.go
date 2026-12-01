package archive

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLimitInflated(t *testing.T) {
	tests := []struct {
		name    string
		limit   int64
		ctx     func(t *testing.T) context.Context
		want    string
		wantErr error
	}{
		{name: "within the budget", limit: 5, ctx: running, want: "hello"},
		{name: "over the budget", limit: 4, ctx: running, wantErr: errTooLarge},
		{name: "no budget", ctx: running, want: "hello"},
		{name: "a context done stops the read", limit: 5, ctx: done, wantErr: context.Canceled},
		{name: "a context done stops the read without a budget", ctx: done, wantErr: context.Canceled},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			ctx := tc.ctx(t)

			// Act
			got, err := io.ReadAll(LimitInflated(ctx, strings.NewReader("hello"), NewBudget(tc.limit)))

			// Assert
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, string(got))
		})
	}
}

func running(t *testing.T) context.Context { return t.Context() }

func done(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}
