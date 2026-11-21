// Package npm is the kit for npm projects: it sets the version of a package.json.
package npm

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/ecosystem/manifest"
)

// Version sets the top-level "version" of a package.json.
var Version = manifest.Editor{Name: "npm package version", Path: "package.json", Edit: setVersion}

// setVersion sets the top-level "version" of a package.json.
func setVersion(content []byte, version string) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(content))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, fmt.Errorf("%w: package.json is not a JSON object", manifest.ErrInvalid)
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", manifest.ErrInvalid, err)
		}
		keyEnd := dec.InputOffset()
		if key != "version" {
			if err := skipValue(dec); err != nil {
				return nil, fmt.Errorf("%w: package.json: %w", manifest.ErrInvalid, err)
			}
			continue
		}
		if v, err := dec.Token(); err != nil {
			return nil, fmt.Errorf("%w: package.json: %w", manifest.ErrInvalid, err)
		} else if _, ok := v.(string); !ok {
			return nil, fmt.Errorf("%w: the version of package.json is not a string", manifest.ErrInvalid)
		}
		end := dec.InputOffset()
		start := keyEnd + int64(bytes.IndexByte(content[keyEnd:end], '"'))
		quoted, err := json.Marshal(version)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", manifest.ErrInvalid, err)
		}
		return manifest.Splice(content, start, end, quoted), nil
	}
	return nil, fmt.Errorf("%w: package.json has no version", manifest.ErrNoVersion)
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
