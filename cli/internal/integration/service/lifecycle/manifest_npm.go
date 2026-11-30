package lifecycle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

var (
	npmVersionEditor = manifestEditor{
		Name: "npm package version", Path: "package.json", Edit: setNPMVersion,
		Companions: []manifestEditor{npmLockfileEditor("package-lock.json"), npmLockfileEditor("npm-shrinkwrap.json")},
	}

	errNotAnObject = errors.New("not a JSON object")
	errNotAString  = errors.New("not a string")
	errNoKey       = errors.New("no such key")
)

func setNPMVersion(content []byte, version string) ([]byte, error) {
	spans, err := versionSpans(content, "package.json", []string{"version"})
	if err != nil {
		return nil, err
	}
	if len(spans) == 0 {
		return nil, fmt.Errorf("%w: package.json has no version", errNoManifestVersion)
	}
	return setVersions(content, version, spans), nil
}

// packages[""].version exists in lockfile v2 and v3 only; v1 has the top-level "version"
// alone.
func npmLockfileEditor(name string) manifestEditor {
	return manifestEditor{
		Name: "npm lockfile version", Path: name,
		Edit: func(content []byte, version string) ([]byte, error) {
			spans, err := versionSpans(content, name, []string{"version"}, []string{"packages", "", "version"})
			if err != nil {
				return nil, err
			}
			return setVersions(content, version, spans), nil
		},
	}
}

// A span includes the quotes; a path the object lacks is skipped.
func versionSpans(content []byte, name string, paths ...[]string) ([]span, error) {
	if !json.Valid(content) {
		return nil, fmt.Errorf("%w: %s is not JSON", errInvalidManifest, name)
	}
	var spans []span
	for _, keys := range paths {
		s, err := stringSpan(content, keys)
		switch {
		case errors.Is(err, errNoKey):
		case err != nil:
			return nil, fmt.Errorf("%w: %s: %q: %w", errInvalidManifest, name, keys, err)
		default:
			spans = append(spans, s)
		}
	}
	return spans, nil
}

// Every other byte of content stays as it was.
func setVersions(content []byte, version string, spans []span) []byte {
	quoted, _ := json.Marshal(version) //nolint:errchkjson // a string always marshals
	slices.SortFunc(spans, func(a, b span) int { return int(b.start - a.start) })
	for _, s := range spans {
		content = splice(content, s.start, s.end, quoted)
	}
	return content
}

type span struct{ start, end int64 }

func stringSpan(content []byte, keys []string) (span, error) {
	var start int64
	dec := json.NewDecoder(bytes.NewReader(content))
	for _, key := range keys {
		found, err := enterMember(dec, key)
		if err != nil {
			return span{}, err
		}
		if !found {
			return span{}, errNoKey
		}
		start = dec.InputOffset()
	}
	v, err := dec.Token()
	if err != nil {
		return span{}, err //nolint:wrapcheck // wrapped by the caller
	}
	if _, ok := v.(string); !ok {
		return span{}, errNotAString
	}
	end := dec.InputOffset()
	return span{start + int64(bytes.IndexByte(content[start:end], '"')), end}, nil
}

// On true, the decoder is at the member's value.
func enterMember(dec *json.Decoder, want string) (bool, error) {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return false, errNotAnObject
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return false, err //nolint:wrapcheck // wrapped by the caller
		}
		if key == want {
			return true, nil
		}
		if err := skipValue(dec); err != nil {
			return false, err
		}
	}
	return false, nil
}

func skipValue(dec *json.Decoder) error {
	depth := 0
	for {
		t, err := dec.Token()
		if err != nil {
			return err //nolint:wrapcheck // wrapped by the caller
		}
		switch t {
		case json.Delim('{'), json.Delim('['):
			depth++
		case json.Delim('}'), json.Delim(']'):
			depth--
		}
		if depth == 0 {
			return nil
		}
	}
}
