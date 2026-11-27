package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/delfimarime/sauron/cli/internal/app/telemetry"
	"github.com/delfimarime/sauron/cli/internal/service"
)

var (
	errGroupConflict = errors.New("group: scenario is in two groups")
	// errGroupName reports a group name that godog's tag filter would read as an expression.
	errGroupName = errors.New("group: invalid name")
)

type featureParser struct {
	tracer trace.Tracer
}

func newFeatureParser(tracer trace.Tracer) service.FeatureParser {
	return &featureParser{tracer: tracer}
}

// Parse names the file in a syntax error; the closed vocabulary is not checked yet.
func (p *featureParser) Parse(ctx context.Context, src service.Source) (service.Feature, error) {
	feature, err := p.parse(ctx, src)
	if err != nil {
		return service.Feature{}, err
	}
	feature.Groups, err = groupsOf(feature.Pickles)
	return feature, err
}

func (p *featureParser) parse(ctx context.Context, src service.Source) (feature service.Feature, err error) {
	_, span := p.tracer.Start(ctx, "parse", trace.WithAttributes(attribute.String("sauron.feature.path", src.Path)))
	defer func() { telemetry.End(span, err) }()
	content, err := os.ReadFile(src.Path)
	if err != nil {
		return service.Feature{}, fmt.Errorf("parser: %w", err)
	}
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return service.Feature{}, fmt.Errorf("parser: %s: %w", src.Path, err)
	}
	pickles := gherkin.Pickles(*doc, src.Path, newID)
	return service.Feature{Source: src, Contents: content, Pickles: pickles, Keywords: keywordsOf(doc, pickles)}, nil
}

// keywordsOf maps each pickle step to the keyword of the step it was made from: the first of
// its AST node ids, the others being an outline's row.
func keywordsOf(doc *messages.GherkinDocument, pickles []*messages.Pickle) map[string]string {
	written := writtenKeywords(doc)
	keywords := map[string]string{}
	for _, p := range pickles {
		for _, s := range p.Steps {
			keywords[s.Id] = written[s.AstNodeIds[0]]
		}
	}
	return keywords
}

// writtenKeywords is the keyword of each step of doc, by AST node id: the backgrounds' and the
// scenarios', a rule's included.
func writtenKeywords(doc *messages.GherkinDocument) map[string]string {
	written := map[string]string{}
	keep := func(background *messages.Background, scenario *messages.Scenario) {
		var steps []*messages.Step
		switch {
		case background != nil:
			steps = background.Steps
		case scenario != nil:
			steps = scenario.Steps
		}
		for _, s := range steps {
			written[s.Id] = strings.TrimSpace(s.Keyword)
		}
	}
	if doc.Feature == nil {
		return written
	}
	for _, c := range doc.Feature.Children {
		keep(c.Background, c.Scenario)
		if c.Rule == nil {
			continue
		}
		for _, rc := range c.Rule.Children {
			keep(rc.Background, rc.Scenario)
		}
	}
	return written
}

// groupsOf leaves out the pickles in no group, and those whose group is an error.
func groupsOf(pickles []*messages.Pickle) (map[string]string, error) {
	groups := map[string]string{}
	var errs []error
	for _, p := range pickles {
		g, err := groupOf(p)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if g != "" {
			groups[p.Id] = g
		}
	}
	return groups, errors.Join(errs...)
}

// groupOf reads the group from the pickle's tags, which already hold the ones cascaded
// from the feature, rule and examples.
func groupOf(p *messages.Pickle) (string, error) {
	var groups []string
	for _, t := range p.Tags {
		name, ok := strings.CutPrefix(t.Name, service.GroupTagPrefix)
		if !ok {
			continue
		}
		if strings.ContainsAny(name, ",~") || strings.Contains(name, "&&") {
			return "", fmt.Errorf("%w: %s:%d: %s: no ',', '~' or '&&'", errGroupName, p.Uri, service.Scenario{Pickle: p}.Line(), t.Name)
		}
		if !slices.Contains(groups, name) {
			groups = append(groups, name)
		}
	}
	switch len(groups) {
	case 0:
		return "", nil
	case 1:
		return groups[0], nil
	}
	tags := make([]string, len(groups))
	for i, g := range groups {
		tags[i] = service.GroupTagPrefix + g
	}
	return "", fmt.Errorf("%w: %s:%d: %s", errGroupConflict, p.Uri, service.Scenario{Pickle: p}.Line(), strings.Join(tags, " and "))
}
