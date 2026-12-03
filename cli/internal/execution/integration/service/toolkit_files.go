package service

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"net/url"
	"slices"
	"strings"
)

var (
	errUnknownAlgorithm = errors.New("service: unknown checksum algorithm")
	ErrInvalidFileRef   = errors.New("service: file reference")
)

type Algorithm string

const (
	AlgorithmMD5    Algorithm = "md5"
	AlgorithmSHA1   Algorithm = "sha1"
	AlgorithmSHA256 Algorithm = "sha256"
	AlgorithmSHA512 Algorithm = "sha512"
)

// All algorithms, the weakest first.
var Algorithms = []Algorithm{AlgorithmMD5, AlgorithmSHA1, AlgorithmSHA256, AlgorithmSHA512}

func (a Algorithm) New() hash.Hash {
	switch a {
	case AlgorithmMD5:
		return md5.New()
	case AlgorithmSHA1:
		return sha1.New()
	case AlgorithmSHA256:
		return sha256.New()
	case AlgorithmSHA512:
		return sha512.New()
	default:
		return nil
	}
}

func (a *Algorithm) UnmarshalText(text []byte) error {
	if !slices.Contains(Algorithms, Algorithm(text)) {
		return fmt.Errorf("%w: %q", errUnknownAlgorithm, text)
	}
	*a = Algorithm(text)
	return nil
}

// Exactly one field of a FileRef is set.
type FileRef struct {
	Alias string
	URL   string
}

// A URL that holds credentials is refused without being quoted.
func (r *FileRef) UnmarshalText(text []byte) error {
	s := string(text)
	if s == "" {
		return fmt.Errorf("%w: neither an alias nor a URL", ErrInvalidFileRef)
	}
	if !strings.Contains(s, "://") {
		*r = FileRef{Alias: s}
		return nil
	}
	u, err := url.Parse(s)
	switch {
	case err == nil && u.User != nil:
		return fmt.Errorf("%w: the URL holds credentials: set them in http.servers", ErrInvalidFileRef)
	case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "":
		return fmt.Errorf("%w %q: not an http or https URL", ErrInvalidFileRef, s)
	}
	*r = FileRef{URL: s}
	return nil
}

func (r FileRef) String() string {
	if r.URL != "" {
		return r.URL
	}
	return r.Alias
}

// A URL or an artifact is fetched once and reused, unless an `again` sentence fetches it
// anew. A failed check wraps expect.ErrNotMet.
