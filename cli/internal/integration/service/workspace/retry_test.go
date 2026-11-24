package workspace

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func TestRetryable(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		wantErr error
	}{
		{name: "an error", err: errBoom, wantErr: ErrRetryable},
		{name: "no error", err: nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			err := tt.err

			// Act
			got := Retryable(err)

			// Assert
			require.ErrorIs(t, got, tt.wantErr)
			if tt.wantErr != nil {
				assert.ErrorIs(t, got, errBoom)
				assert.EqualError(t, got, errBoom.Error(), "the message stays the error's")
			}
		})
	}
}

func TestStatusError(t *testing.T) {
	tests := []struct {
		code          int
		wantNotFound  bool
		wantRetryable bool
		wantMsg       string
	}{
		{code: http.StatusNotFound, wantNotFound: true, wantMsg: "boom: service: not found"},
		{code: http.StatusUnauthorized, wantMsg: "boom"},
		{code: http.StatusForbidden, wantMsg: "boom"},
		{code: http.StatusGone, wantMsg: "boom"},
		{code: http.StatusTooManyRequests, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusInternalServerError, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusBadGateway, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusServiceUnavailable, wantRetryable: true, wantMsg: "boom"},
		{code: http.StatusOK, wantMsg: "boom"},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.code), func(t *testing.T) {
			// Arrange
			err := errBoom

			// Act
			got := StatusError(tt.code, err)

			// Assert
			require.ErrorIs(t, got, errBoom)
			assert.EqualError(t, got, tt.wantMsg)
			assert.Equal(t, tt.wantNotFound, errors.Is(got, service.ErrNotFound))
			assert.Equal(t, tt.wantRetryable, errors.Is(got, ErrRetryable))
		})
	}
}

func TestRetryableReads(t *testing.T) {
	tests := []struct {
		name          string
		r             io.Reader
		wantContent   string
		wantErr       error
		wantRetryable bool
	}{
		{name: "the whole body", r: strings.NewReader("PK-app"), wantContent: "PK-app"},
		{
			name:        "a body cut short",
			r:           io.MultiReader(strings.NewReader("PK"), iotest.ErrReader(io.ErrUnexpectedEOF)),
			wantContent: "PK", wantErr: io.ErrUnexpectedEOF, wantRetryable: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var buf strings.Builder

			// Act
			_, err := io.Copy(&buf, RetryableReads(tt.r))

			// Assert
			assert.Equal(t, tt.wantContent, buf.String())
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantRetryable, errors.Is(err, ErrRetryable))
		})
	}
}
