package protocol

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHandshake(t *testing.T) {
	tests := []struct {
		name string
		got  any
		want any
	}{
		{name: "protocol version", got: Handshake.ProtocolVersion, want: uint(1)},
		{name: "magic cookie key", got: Handshake.MagicCookieKey, want: "SAURON_PLUGIN"},
		{name: "magic cookie value", got: Handshake.MagicCookieValue, want: "sauron"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Assert
			assert.Equal(t, tt.want, tt.got)
		})
	}
}
