package workspace

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRedact(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "a transport error loses the URL's user and query",
			err:  &url.Error{Op: "Get", URL: "https://u:p@blob.test/2?sig=SIGNATURE#f", Err: errBoom},
			want: `Get "https://blob.test/2": boom`,
		},
		{name: "a URL that does not parse is not quoted", err: &url.Error{Op: "Get", URL: "://\x7f?sig=SIGNATURE", Err: errBoom}, want: `Get "<invalid URL>": boom`},
		{name: "another error is left as is", err: errBoom, want: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := Redact(tt.err)

			// Assert
			assert.EqualError(t, got, tt.want)
		})
	}
}
