package http

import (
	"fmt"
	"os"
)

// hostFiles reads the host's credential files, each once and only when asked.
type hostFiles struct {
	netrc    once[*netrcFile]
	settings once[*settingsFile]
}

func newHostFiles(netrc, settings string) *hostFiles {
	return &hostFiles{
		netrc: once[*netrcFile]{read: func() (*netrcFile, error) {
			return readHostFile("netrc file", netrc, parseNetrcFile)
		}},
		settings: once[*settingsFile]{read: func() (*settingsFile, error) {
			return readHostFile("maven settings file", settings, parseSettingsFile)
		}},
	}
}

// once keeps what read returns the first time it succeeds.
type once[T any] struct {
	read func() (T, error)
	v    T
	done bool
}

func (o *once[T]) get() (T, error) {
	if !o.done {
		v, err := o.read()
		if err != nil {
			return v, err
		}
		o.v, o.done = v, true
	}
	return o.v, nil
}

// readHostFile parses the file at path; its errors name the file by label and path.
func readHostFile[T any](label, path string, parse func(path string, data []byte) (T, error)) (T, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		var f T
		if f, err = parse(path, data); err == nil {
			return f, nil
		}
	}
	var zero T
	return zero, fmt.Errorf("%s %q: %w", label, path, err)
}
