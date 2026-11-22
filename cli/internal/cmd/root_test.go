package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "run is attached", args: []string{"run"}, want: "run"},
		{name: "validate is attached", args: []string{"validate"}, want: "validate"},
		{name: "vocabulary is attached", args: []string{"vocabulary"}, want: "vocabulary"},
		{name: "vocab is its alias", args: []string{"vocab"}, want: "vocabulary"},
		{name: "version is attached", args: []string{"version"}, want: "version"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			root := New(build.Name, build.Version, build.Hash)

			// Act
			c, _, err := root.Find(tt.args)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, c.Name())
			assert.Same(t, root, c.Parent())
		})
	}
}
