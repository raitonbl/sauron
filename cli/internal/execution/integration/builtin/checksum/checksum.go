// Package checksum digests scenario files and reads checksum files.
package checksum

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service/expect"
)

var (
	errUnknownAlgorithm = errors.New("checksum: unknown algorithm")
	errInvalidDigest    = errors.New("checksum: digest")
	errChecksumFile     = errors.New("checksum: checksum file")
)

var (
	hexDigest = regexp.MustCompile(`^[0-9a-fA-F]+$`)
	// A sha256sum line: the digest, then two spaces or a space and a star.
	gnuLine = regexp.MustCompile(`^([0-9a-fA-F]+) [ *](.+)$`)
	// The BSD form, also written by sha256sum --tag.
	bsdLine = regexp.MustCompile(`^[A-Za-z0-9-]+ \((.+)\) = ([0-9a-fA-F]+)$`)
)

type Hasher struct{}

func New() *Hasher {
	return &Hasher{}
}

// Returns the lowercase hex digest of the file at path.
func (h *Hasher) Sum(path string, alg service.Algorithm) (string, error) {
	d := alg.New()
	if d == nil {
		return "", fmt.Errorf("%w: %q", errUnknownAlgorithm, alg)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("checksum: %w", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := io.Copy(d, f); err != nil {
		return "", fmt.Errorf("checksum: %s: %w", filepath.Base(path), err)
	}
	return hex.EncodeToString(d.Sum(nil)), nil
}

// Checks the file at path has digest, hex in any case.
func (h *Hasher) Verify(path string, alg service.Algorithm, digest string) error {
	want := strings.ToLower(strings.TrimSpace(digest))
	if d := alg.New(); d != nil && (len(want) != 2*d.Size() || !hexDigest.MatchString(want)) {
		return fmt.Errorf("%w %q: not a %s digest of %d hex digits", errInvalidDigest, digest, alg, 2*d.Size())
	}
	got, err := h.Sum(path, alg)
	if err != nil {
		return err
	}
	if got != want {
		return &step.MismatchError{Expected: want, Actual: got, Err: fmt.Errorf("checksum: %w: %s has the %s checksum %s, not %s", expect.ErrNotMet, filepath.Base(path), alg, got, want)}
	}
	return nil
}

// Checks the file at path against the checksum file at checksumFile: the digest it gives for the
// path's base name, the algorithm inferred from its length.
func (h *Hasher) VerifyAgainstChecksumFile(path, checksumFile string) error {
	name := filepath.Base(path)
	digest, err := h.digestIn(checksumFile, name)
	if err != nil {
		return err
	}
	for _, alg := range service.Algorithms {
		if 2*alg.New().Size() == len(digest) {
			return h.Verify(path, alg, digest)
		}
	}
	return fmt.Errorf("%w %q for %s: its length is no algorithm's", errInvalidDigest, digest, name)
}

// A bare digest, or the one sha256sum or BSD line naming name or a path ending in it.
func (h *Hasher) digestIn(sums, name string) (string, error) {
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
		if e, ok := h.parseLine(l); ok && path.Base(e.file) == name && !slices.Contains(found, e.digest) {
			found = append(found, e.digest)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("%w %s: no digest for %s", errChecksumFile, filepath.Base(sums), name)
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("%w %s: %d different digests for %s", errChecksumFile, filepath.Base(sums), len(found), name)
	}
}

type checksumLine struct{ digest, file string }

func (h *Hasher) parseLine(l string) (checksumLine, bool) {
	if m := gnuLine.FindStringSubmatch(l); m != nil {
		return checksumLine{strings.ToLower(m[1]), strings.TrimPrefix(m[2], "./")}, true
	}
	if m := bsdLine.FindStringSubmatch(l); m != nil {
		return checksumLine{strings.ToLower(m[2]), strings.TrimPrefix(m[1], "./")}, true
	}
	return checksumLine{}, false
}
