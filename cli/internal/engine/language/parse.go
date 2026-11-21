package language

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/spf13/afero"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const tracerName = "github.com/delfimarime/hecate/cli/internal/engine/language"

// Parse reads and parses one feature file and compiles its scenarios into gherkin's
// pickles. A syntax error names the file. The closed vocabulary is not checked yet.
// It records a span per file under ctx's.
func Parse(ctx context.Context, fsys afero.Fs, src Source) (feature Feature, err error) {
	_, span := otel.Tracer(tracerName).Start(ctx, "parse", trace.WithAttributes(attribute.String("hecate.feature.path", src.Path)))
	defer func() {
		if err != nil {
			span.RecordError(err)
			span.SetStatus(codes.Error, err.Error())
		}
		span.End()
	}()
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
