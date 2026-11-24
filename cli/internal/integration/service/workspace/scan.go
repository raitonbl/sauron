package workspace

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"regexp"
)

const chunk = 32 << 10

// Contains reads r until it finds text, holding one chunk and len(text)-1 bytes at most.
func Contains(r io.Reader, text string) (bool, error) {
	return contains(r, text, chunk)
}

// Matches reads r until re matches, holding one chunk at most. A read error fails it
// unless re matched before.
func Matches(r io.Reader, re *regexp.Regexp) (bool, error) {
	return matches(r, re, chunk)
}

// contains keeps the last len(text)-1 bytes of each read, so a text across two reads is
// still found.
func contains(r io.Reader, text string, size int) (bool, error) {
	if text == "" {
		return true, nil
	}
	want, keep := []byte(text), len(text)-1
	buf := make([]byte, keep+size)
	held := 0
	for {
		n, err := r.Read(buf[held:])
		held += n
		if bytes.Contains(buf[:held], want) {
			return true, nil
		}
		if errors.Is(err, io.EOF) {
			return false, nil
		}
		if err != nil {
			return false, err //nolint:wrapcheck // the caller names what it reads
		}
		if held > keep {
			held = copy(buf, buf[held-keep:held])
		}
	}
}

func matches(r io.Reader, re *regexp.Regexp, size int) (bool, error) {
	rr := &runeReader{r: bufio.NewReaderSize(r, size)}
	if re.MatchReader(rr) {
		return true, nil
	}
	return false, rr.err
}

// runeReader keeps the read error regexp.MatchReader takes for the end of the input.
type runeReader struct {
	r   *bufio.Reader
	err error
}

func (rr *runeReader) ReadRune() (rune, int, error) {
	c, n, err := rr.r.ReadRune()
	if err != nil && !errors.Is(err, io.EOF) {
		rr.err = err
	}
	return c, n, err //nolint:wrapcheck // regexp reads io.EOF as the end of the input
}
