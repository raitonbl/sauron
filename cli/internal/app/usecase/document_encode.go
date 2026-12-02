package usecase

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"go.yaml.in/yaml/v3"
)

const (
	DocumentFormatJSON = "json"
	DocumentFormatYAML = "yaml"
)

var ErrUnknownDocumentFormat = errors.New("unknown format")

func CheckDocumentFormat(format string) error {
	switch format {
	case DocumentFormatJSON, DocumentFormatYAML:
		return nil
	default:
		return fmt.Errorf("%w %q: use %s or %s", ErrUnknownDocumentFormat, format, DocumentFormatJSON, DocumentFormatYAML)
	}
}

// Returns doc indented by two; JSON leaves <, > and & as they are.
func EncodeDocument(doc any, format string) ([]byte, error) {
	if err := CheckDocumentFormat(format); err != nil {
		return nil, err
	}
	var (
		b   bytes.Buffer
		err error
	)
	if format == DocumentFormatJSON {
		enc := json.NewEncoder(&b)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(doc)
	} else {
		enc := yaml.NewEncoder(&b)
		enc.SetIndent(2)
		if err = enc.Encode(doc); err == nil {
			err = enc.Close()
		}
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", format, err)
	}
	return b.Bytes(), nil
}
