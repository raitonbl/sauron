package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewVersionCmd(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    string
		wantMsg string
	}{
		{name: "prints the build", want: "sauron 0.0.1-SNAPSHOT (abc)\n"},
		{name: "takes no argument", args: []string{"extra"}, wantMsg: `unknown command "extra"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := newVersionCmd(build)

			// Act
			out, err := executeCommand(t, c, tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tt.want, out)
		})
	}
}

func TestVersion(t *testing.T) {
	tests := []struct {
		name     string
		writeErr error
		want     string
		wantErr  error
	}{
		{name: "prints the name, the version and the hash", want: "sauron 0.0.1-SNAPSHOT (abc)\n"},
		{name: "reports an output that cannot be written", writeErr: errWrite, wantErr: errWrite},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := version(out, build)

			// Assert
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			if tt.want != "" {
				assert.Equal(t, tt.want, written.String())
			}
		})
	}
}
