package service

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strconv"

	gherkin "github.com/cucumber/gherkin/go/v42"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
)

type Parser struct {
	tracer trace.Tracer
}

func NewParser(tracer trace.Tracer) *Parser {
	return &Parser{tracer: tracer}
}

// Parse names the file in a syntax error; the closed vocabulary is not checked yet.
func (p *Parser) Parse(ctx context.Context, src Source) (feature Feature, err error) {
	_, span := p.tracer.Start(ctx, "parse", trace.WithAttributes(attribute.String("sauron.feature.path", src.Path)))
	defer func() { telemetry.End(span, err) }()
	content, err := os.ReadFile(src.Path)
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
