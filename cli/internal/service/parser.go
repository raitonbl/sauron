package service

import (
	"bytes"
	"context"
	"fmt"
	"strconv"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"github.com/spf13/afero"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

// Parser reads and parses feature files from a filesystem and records a span per file.
type Parser struct {
	fs     afero.Fs
	tracer trace.Tracer
}

// NewParser returns the Parser that reads feature files from fs and traces with tracer.
func NewParser(fs afero.Fs, tracer trace.Tracer) *Parser {
	return &Parser{fs: fs, tracer: tracer}
}

// Parse reads and parses one feature file and compiles its scenarios into gherkin's
// pickles. A syntax error names the file. The closed vocabulary is not checked yet.
// It records a span per file under ctx's.
func (p *Parser) Parse(ctx context.Context, src Source) (feature Feature, err error) {
	_, span := p.tracer.Start(ctx, "parse", trace.WithAttributes(attribute.String("sauron.feature.path", src.Path)))
	defer func() { telemetry.End(span, err) }()
	content, err := afero.ReadFile(p.fs, src.Path)
	if err != nil {
		return Feature{}, fmt.Errorf("parser: %w", err)
	}
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return Feature{}, fmt.Errorf("parser: %s: %w", src.Path, err)
	}
	return Feature{Source: src, Contents: content, Pickles: gherkin.Pickles(*doc, src.Path, newID)}, nil
}
