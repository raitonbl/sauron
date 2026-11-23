// Package checksum digests scenario files and reads checksum files.
package checksum

import (
	"bufio"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
	"github.com/delfimarime/sauron/cli/internal/integration/service/expect"
)

var (
	errAlgorithm = errors.New("checksum: unknown algorithm")
	errDigest    = errors.New("checksum: digest")
	errSums      = errors.New("checksum: checksum file")
)

// hashes are the algorithms, each with its hash and the hex length of its digest.
var hashes = map[service.Algorithm]struct {
	new    func() hash.Hash
	length int
}{
	service.AlgorithmMD5:    {md5.New, 2 * md5.Size},
	service.AlgorithmSHA1:   {sha1.New, 2 * sha1.Size},
	service.AlgorithmSHA256: {sha256.New, 2 * sha256.Size},
	service.AlgorithmSHA512: {sha512.New, 2 * sha512.Size},
}

var (
	hexDigest = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	// gnuLine is a sha256sum line: the digest, then two spaces or a space and a star.
	gnuLine = regexp.MustCompile(`^([0-9a-fA-F]+) [ *](.+)$`)
	// bsdLine is the BSD form, also written by sha256sum --tag.
	bsdLine = regexp.MustCompile(`^[A-Za-z0-9-]+ \((.+)\) = ([0-9a-fA-F]+)$`)
)

type Hasher struct{}

func New() *Hasher {
	return &Hasher{}
}

// Sum is the lowercase hex digest of the file at path.
func (h *Hasher) Sum(path string, alg service.Algorithm) (string, error) {
	hs, ok := hashes[alg]
	if !ok {
		return "", fmt.Errorf("%w: %q", errAlgorithm, alg)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("checksum: %w", err)
	}
	defer func() { _ = f.Close() }()
	d := hs.new()
	if _, err := io.Copy(d, f); err != nil {
		return "", fmt.Errorf("checksum: %s: %w", filepath.Base(path), err)
	}
	return hex.EncodeToString(d.Sum(nil)), nil
}

// Verify checks the file at path has digest, hex in any case.
func (h *Hasher) Verify(path string, alg service.Algorithm, digest string) error {
	want := strings.ToLower(strings.TrimSpace(digest))
	if hs, ok := hashes[alg]; ok && (len(want) != hs.length || !hexDigest.MatchString(want)) {
		return fmt.Errorf("%w %q: not a %s digest of %d hex digits", errDigest, digest, alg, hs.length)
	}
	got, err := h.Sum(path, alg)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("checksum: %w: %s has the %s checksum %s, not %s", expect.ErrNotMet, filepath.Base(path), alg, got, want)
	}
	return nil
}

// VerifyFile checks the file at path against the checksum file at sums: the digest it
// gives for the path's base name, the algorithm inferred from its length.
func (h *Hasher) VerifyFile(path, sums string) error {
	name := filepath.Base(path)
	digest, err := digestIn(sums, name)
	if err != nil {
		return err
	}
	for alg, hs := range hashes {
		if hs.length == len(digest) {
			return h.Verify(path, alg, digest)
		}
	}
	return fmt.Errorf("%w %q for %s: its length is no algorithm's", errDigest, digest, name)
}

// digestIn is the digest the checksum file at sums gives for name: a bare digest, or the
// one line, sha256sum or BSD, naming it or a path ending in it.
func digestIn(sums, name string) (string, error) {
	f, err := os.Open(sums)
	if err != nil {
		return "", fmt.Errorf("checksum: %w", err)
	}
	defer func() { _ = f.Close() }()
	var lines []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		if l := strings.TrimSpace(s.Text()); l != "" && !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	if err := s.Err(); err != nil {
		return "", fmt.Errorf("checksum: %s: %w", filepath.Base(sums), err)
	}
	if len(lines) == 1 && hexDigest.MatchString(lines[0]) {
		return strings.ToLower(lines[0]), nil
	}
	var found []string
	for _, l := range lines {
		if digest, file, ok := parseLine(l); ok && path.Base(file) == name && !slices.Contains(found, digest) {
			found = append(found, digest)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("%w %s: no digest for %s", errSums, filepath.Base(sums), name)
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("%w %s: %d different digests for %s", errSums, filepath.Base(sums), len(found), name)
	}
}

// parseLine reads a sha256sum or BSD line into its lowercase digest and file name.
func parseLine(l string) (digest, file string, ok bool) {
	if m := gnuLine.FindStringSubmatch(l); m != nil {
		return strings.ToLower(m[1]), strings.TrimPrefix(m[2], "./"), true
	}
	if m := bsdLine.FindStringSubmatch(l); m != nil {
		return strings.ToLower(m[2]), strings.TrimPrefix(m[1], "./"), true
	}
	return "", "", false
}
