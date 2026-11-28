package usecase

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

type ctxKey struct{}

func TestUseCaseFunc(t *testing.T) {
	tests := []struct {
		name    string
		f       UseCaseFunc[string, string]
		req     string
		ctx     func(t *testing.T) context.Context
		want    string
		wantErr error
	}{
		{
			name: "the request reaches the function",
			f:    func(_ context.Context, req string) (string, error) { return req + "!", nil },
			req:  "a",
			ctx:  func(t *testing.T) context.Context { return t.Context() },
			want: "a!",
		},
		{
			name: "the ctx reaches the function",
			f: func(ctx context.Context, _ string) (string, error) {
				return ctx.Value(ctxKey{}).(string), nil
			},
			ctx:  func(t *testing.T) context.Context { return context.WithValue(t.Context(), ctxKey{}, "v") },
			want: "v",
		},
		{
			name:    "the error is returned as is",
			f:       func(context.Context, string) (string, error) { return "", errBoom },
			ctx:     func(t *testing.T) context.Context { return t.Context() },
			wantErr: errBoom,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var uc UseCase[string, string] = tt.f

			// Act
			got, err := uc.Execute(tt.ctx(t), tt.req)

			// Assert
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantErr, err)
		})
	}
}
