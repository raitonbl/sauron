package http

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errParse = errors.New("parse")

func TestReadHostFile(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	present := filepath.Join(dir, "present")
	require.NoError(t, os.WriteFile(present, []byte("content"), 0o600))
	missing := filepath.Join(dir, "missing")
	parse := func(path string, data []byte) (string, error) { return path + ":" + string(data), nil }
	refuse := func(string, []byte) (string, error) { return "", errParse }
	tests := []struct {
		name    string
		path    string
		parse   func(path string, data []byte) (string, error)
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "a file parsed with its path", path: present, parse: parse, want: present + ":content"},
		{name: "a file that is not there", path: missing, parse: parse, wantErr: os.ErrNotExist, wantMsg: `host file "` + missing + `": open ` + missing + ": no such file or directory"},
		{name: "a file that does not parse", path: present, parse: refuse, wantErr: errParse, wantMsg: `host file "` + present + `": parse`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := readHostFile("host file", tt.path, tt.parse)

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCachedRead(t *testing.T) {
	// Arrange
	reads := 0
	var failures []error
	o := cachedRead[int]{read: func() (int, error) {
		reads++
		if len(failures) > 0 {
			err := failures[0]
			failures = failures[1:]
			return 0, err
		}
		return reads, nil
	}}
	failures = []error{errParse}

	// Act
	_, first := o.get()
	second, secondErr := o.get()
	third, thirdErr := o.get()

	// Assert
	require.ErrorIs(t, first, errParse, "a failure is returned and not kept")
	require.NoError(t, secondErr)
	require.NoError(t, thirdErr)
	assert.Equal(t, 2, second)
	assert.Equal(t, second, third)
	assert.Equal(t, 2, reads, "a success is read once")
}
