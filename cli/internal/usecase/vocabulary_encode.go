package usecase

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

const (
	VocabularyFormatJSON = "json"
	VocabularyFormatYAML = "yaml"
)

var ErrUnknownVocabularyFormat = errors.New("unknown format")

func CheckVocabularyFormat(format string) error {
	switch format {
	case VocabularyFormatJSON, VocabularyFormatYAML:
		return nil
	default:
		return fmt.Errorf("%w %q: use %s or %s", ErrUnknownVocabularyFormat, format, VocabularyFormatJSON, VocabularyFormatYAML)
	}
}

// Encode writes the document indented by two; JSON leaves <, > and & as they are.
func (v *Vocabulary) Encode(w io.Writer, format string) error {
	if err := CheckVocabularyFormat(format); err != nil {
		return err
	}
	var err error
	if format == VocabularyFormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		err = enc.Encode(v)
	} else {
		enc := yaml.NewEncoder(w)
		enc.SetIndent(2)
		if err = enc.Encode(v); err == nil {
			err = enc.Close()
		}
	}
	if err != nil {
		return fmt.Errorf("encode vocabulary: %w", err)
	}
	return nil
}
