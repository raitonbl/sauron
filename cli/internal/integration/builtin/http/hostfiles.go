package http

import (
	"fmt"
	"os"
)

// Reads the host's credential files, each once and only when asked.
type hostFiles struct {
	netrc         cachedRead[*netrcFile]
	mavenSettings cachedRead[*mavenSettingsFile]
}

func newHostFiles(netrc, settings string) *hostFiles {
	return &hostFiles{
		netrc: cachedRead[*netrcFile]{read: func() (*netrcFile, error) {
			return readHostFile("netrc file", netrc, parseNetrcFile)
		}},
		mavenSettings: cachedRead[*mavenSettingsFile]{read: func() (*mavenSettingsFile, error) {
			return readHostFile("maven settings file", settings, parseMavenSettingsFile)
		}},
	}
}

// A failed read is tried again on the next get.
type cachedRead[T any] struct {
	read func() (T, error)
	v    T
	done bool
}

func (o *cachedRead[T]) get() (T, error) {
	if !o.done {
		v, err := o.read()
		if err != nil {
			return v, err
		}
		o.v, o.done = v, true
	}
	return o.v, nil
}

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
