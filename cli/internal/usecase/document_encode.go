package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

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

// Writes doc indented by two; JSON leaves <, > and & as they are.
func EncodeDocument(w io.Writer, doc any, format string) error {
	if err := CheckDocumentFormat(format); err != nil {
		return err
	}
	var err error
	if format == DocumentFormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(doc)
	} else {
		enc := yaml.NewEncoder(w)
		enc.SetIndent(2)
		if err = enc.Encode(doc); err == nil {
			err = enc.Close()
		}
	}
	if err != nil {
		return fmt.Errorf("%s: %w", format, err)
	}
	return nil
}
