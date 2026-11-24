package lifecycle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

var (
	// npmVersionEditor sets the top-level "version" of an npm package.json, and of the
	// lockfile beside it.
	npmVersionEditor = manifestEditor{
		Name: "npm package version", Path: "package.json", Edit: npmVersion,
		Companions: []manifestEditor{npmLockfileEditor("package-lock.json"), npmLockfileEditor("npm-shrinkwrap.json")},
	}

	errNotAnObject = errors.New("not a JSON object")
	errNotAString  = errors.New("not a string")
)

// npmVersion sets the top-level "version" of a package.json.
func npmVersion(content []byte, version string) ([]byte, error) {
	spans, err := versionSpans(content, "package.json", []string{"version"})
	if err != nil {
		return nil, err
	}
	if len(spans) == 0 {
		return nil, fmt.Errorf("%w: package.json has no version", errNoManifestVersion)
	}
	return setVersions(content, version, spans), nil
}

// npmLockfileEditor sets the root version of the lockfile called name: the top-level
// "version", and "version" of packages[""] (lockfile v2 and v3; v1 has only the first).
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

// versionSpans returns where the string at each of the member paths sits in the JSON
// object content, quotes included, skipping a path the object lacks.
func versionSpans(content []byte, name string, paths ...[]string) ([][2]int64, error) {
	if !json.Valid(content) {
		return nil, fmt.Errorf("%w: %s is not JSON", errInvalidManifest, name)
	}
	var spans [][2]int64
	for _, keys := range paths {
		start, end, found, err := stringSpan(content, keys)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %q: %w", errInvalidManifest, name, keys, err)
		}
		if found {
			spans = append(spans, [2]int64{start, end})
		}
	}
	return spans, nil
}

// setVersions replaces each span of content with version, leaving every other byte unchanged.
func setVersions(content []byte, version string, spans [][2]int64) []byte {
	quoted, _ := json.Marshal(version) //nolint:errchkjson // a string always marshals
	slices.SortFunc(spans, func(a, b [2]int64) int { return int(b[0] - a[0]) })
	for _, s := range spans {
		content = splice(content, s[0], s[1], quoted)
	}
	return content
}

// stringSpan returns where the string at keys, nested in the JSON object content, sits,
// quotes included, and whether it is there.
func stringSpan(content []byte, keys []string) (start, end int64, found bool, err error) {
	dec := json.NewDecoder(bytes.NewReader(content))
	for _, key := range keys {
		if found, err = enterMember(dec, key); !found || err != nil {
			return 0, 0, false, err
		}
		start = dec.InputOffset()
	}
	v, err := dec.Token()
	if err != nil {
		return 0, 0, false, err //nolint:wrapcheck // wrapped by the caller
	}
	if _, ok := v.(string); !ok {
		return 0, 0, false, errNotAString
	}
	end = dec.InputOffset()
	return start + int64(bytes.IndexByte(content[start:end], '"')), end, true, nil
}

// enterMember reads the key of the object the decoder is at, up to the one called want,
// and reports whether it found it. The decoder is then at the member's value.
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

// skipValue reads past the next value, nested objects and arrays included.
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
