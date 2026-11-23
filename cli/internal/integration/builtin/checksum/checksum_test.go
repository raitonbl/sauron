package checksum

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

// The digests of "hello\n".
const (
	helloMD5    = "b1946ac92492d2347c6235b4d2611184"
	helloSHA1   = "f572d396fae9206628714fb2ce00f72e94f2258f"
	helloSHA256 = "5891b5b522d5df086d0ff0b110fbd9d21bb4fc7163af34d08286a2e846f6be03"
	helloSHA512 = "e7c22b994c59d9cf2b48e549b1e24666636045930d3da7c1acb299d1c3b7f931f94aae41edda2c2b207a36e10f8bcb8d45223e54878f5b316e7ce3b6bc019629"
)

// writeFile writes content to a file named name in a new folder, and returns its path.
func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
	return p
}

func TestHasherSum(t *testing.T) {
	tests := []struct {
		name    string
		alg     service.Algorithm
		missing bool
		want    string
		wantErr bool
	}{
		{name: "md5", alg: service.AlgorithmMD5, want: helloMD5},
		{name: "sha1", alg: service.AlgorithmSHA1, want: helloSHA1},
		{name: "sha256", alg: service.AlgorithmSHA256, want: helloSHA256},
		{name: "sha512", alg: service.AlgorithmSHA512, want: helloSHA512},
		{name: "an unknown algorithm", alg: "crc32", wantErr: true},
		{name: "a missing file", alg: service.AlgorithmSHA256, missing: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := writeFile(t, "app.zip", "hello\n")
			if tt.missing {
				p += ".missing"
			}

			// Act
			got, err := New().Sum(p, tt.alg)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.True(t, strings.HasPrefix(err.Error(), "checksum: "), err.Error())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestHasherVerify(t *testing.T) {
	tests := []struct {
		name       string
		alg        service.Algorithm
		digest     string
		wantErr    bool
		wantNotMet bool
	}{
		{name: "the same digest", alg: service.AlgorithmSHA256, digest: helloSHA256},
		{name: "the same digest in uppercase", alg: service.AlgorithmSHA1, digest: strings.ToUpper(helloSHA1)},
		{name: "the digest around spaces", alg: service.AlgorithmMD5, digest: " " + helloMD5 + " "},
		{name: "another digest", alg: service.AlgorithmSHA256, digest: strings.Repeat("0", 64), wantErr: true, wantNotMet: true},
		{name: "a digest of another algorithm", alg: service.AlgorithmSHA256, digest: helloMD5, wantErr: true},
		{name: "a digest that is not hex", alg: service.AlgorithmMD5, digest: strings.Repeat("z", 32), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := writeFile(t, "app.zip", "hello\n")

			// Act
			err := New().Verify(p, tt.alg, tt.digest)

			// Assert
			if !tt.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Equal(t, tt.wantNotMet, errorIsNotMet(err), err.Error())
		})
	}
}

func TestHasherVerifyFile(t *testing.T) {
	tests := []struct {
		name       string
		sums       string
		noSums     bool
		wantErr    bool
		wantNotMet bool
	}{
		{name: "a bare digest", sums: helloSHA256 + "\n"},
		{name: "a bare md5 digest", sums: helloMD5},
		{name: "sha256sum lines", sums: strings.Repeat("0", 64) + "  other.zip\n" + helloSHA256 + "  app.zip\n"},
		{name: "a sha256sum line in binary mode", sums: helloSHA256 + " *app.zip\n"},
		{name: "a sha512sum line with a folder", sums: helloSHA512 + "  dist/app.zip\n"},
		{name: "the BSD form", sums: "SHA1 (other.zip) = " + strings.Repeat("0", 40) + "\nSHA1 (app.zip) = " + helloSHA1 + "\n"},
		{name: "comments and blank lines", sums: "# release 1.4.0\n\n" + helloSHA256 + "  app.zip\n"},
		{name: "another digest for the file", sums: strings.Repeat("0", 64) + "  app.zip\n", wantErr: true, wantNotMet: true},
		{name: "no digest for the file", sums: helloSHA256 + "  other.zip\n", wantErr: true},
		{name: "two digests for the file", sums: helloSHA256 + "  a/app.zip\n" + strings.Repeat("0", 64) + "  b/app.zip\n", wantErr: true},
		{name: "a digest of no algorithm", sums: "abcd  app.zip\n", wantErr: true},
		{name: "an empty file", sums: "", wantErr: true},
		{name: "a missing checksum file", noSums: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := writeFile(t, "app.zip", "hello\n")
			sums := writeFile(t, "SHA256SUMS", tt.sums)
			if tt.noSums {
				sums += ".missing"
			}

			// Act
			err := New().VerifyFile(p, sums)

			// Assert
			if !tt.wantErr {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.True(t, strings.HasPrefix(err.Error(), "checksum: "), err.Error())
			assert.Equal(t, tt.wantNotMet, errorIsNotMet(err), err.Error())
		})
	}
}

func errorIsNotMet(err error) bool {
	return errors.Is(err, expect.ErrNotMet)
}
