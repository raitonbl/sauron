package lifecycle

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// NPMVersionEditor sets the top-level "version" of an npm package.json.
var NPMVersionEditor = ManifestEditor{Name: "npm package version", Path: "package.json", Edit: npmVersion}

// npmVersion sets the top-level "version" of a package.json.
func npmVersion(content []byte, version string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(content))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("%w: package.json is not a JSON object", ErrInvalidManifest)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", ErrInvalidManifest, err)
		}
		keyEnd := dec.InputOffset()
		if key != "version" {
			if err := skipValue(dec); err != nil {
				return nil, fmt.Errorf("%w: package.json: %w", ErrInvalidManifest, err)
			}
			continue
		}
		if v, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", ErrInvalidManifest, err)
		} else if _, ok := v.(string); !ok {
			return nil, fmt.Errorf("%w: the version of package.json is not a string", ErrInvalidManifest)
		}
		end := dec.InputOffset()
		start := keyEnd + int64(bytes.IndexByte(content[keyEnd:end], '"'))
		quoted, err := json.Marshal(version)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
		}
		return splice(content, start, end, quoted), nil
	}
	return nil, fmt.Errorf("%w: package.json has no version", ErrNoManifestVersion)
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
