package language

import (
	"bytes"
	"fmt"
	"strconv"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/spf13/afero"
)

// Parse reads and parses one feature file and compiles its scenarios into gherkin's
// pickles. A syntax error names the file. The closed vocabulary is not checked yet.
func Parse(fsys afero.Fs, src Source) (Feature, error) {
	content, err := afero.ReadFile(fsys, src.Path)
	if err != nil {
		return Feature{}, fmt.Errorf("language: %w", err)
	}
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return Feature{}, fmt.Errorf("language: %s: %w", src.Path, err)
	}
	return Feature{Source: src, Contents: content, Pickles: gherkin.Pickles(*doc, src.Path, newID)}, nil
}
