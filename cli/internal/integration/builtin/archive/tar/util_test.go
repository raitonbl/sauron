package tar

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/delfimarime/sauron/cli/internal/integration/builtin/archive"
	"github.com/stretchr/testify/require"
)

var errBoom = errors.New("boom")

// member is one entry of a tar a test builds; a zero type is a regular file.
type member struct {
	name     string
	body     string
	typeflag byte
	linkname string
	mode     int64
}

func tarOf(t *testing.T, members ...member) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, m := range members {
		h := &tar.Header{Name: m.name, Typeflag: m.typeflag, Linkname: m.linkname, Mode: m.mode}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(m.body))
		}
		require.NoError(t, w.WriteHeader(h))
		if h.Typeflag == tar.TypeReg {
			_, err := w.Write([]byte(m.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	return buf.Bytes()
}

// v7Of is a tar of the file "a.txt" whose header has no ustar magic, as the tars before
// POSIX wrote, with a checksum computed by sum. A high byte after the name's end makes
// the unsigned and the signed sums differ.
func v7Of(t *testing.T, sum func(block []byte) int64) []byte {
	t.Helper()
	data := tarOf(t, member{name: "a.txt", body: "x", mode: 0o644})
	block := data[:blockSize]
	block[99] = 0xe9
	clear(block[magicOffset : magicOffset+8])
	copy(block[checksumOffset:checksumOffset+checksumSize], "        ")
	copy(block[checksumOffset:], fmt.Sprintf("%06o\x00 ", sum(block)))
	return data
}

func unsignedSum(block []byte) int64 {
	var n int64
	for _, c := range block {
		n += int64(c)
	}
	return n
}

type walked struct {
	entry archive.Entry
	body  string
}

func walkAll(t *testing.T, r archive.Reader) ([]walked, error) {
	t.Helper()
	var got []walked
	err := r.Walk(func(e archive.Entry, content io.Reader) error {
		b, err := io.ReadAll(content)
		require.NoError(t, err)
		got = append(got, walked{entry: e, body: string(b)})
		return nil
	})
	return got, err
}
