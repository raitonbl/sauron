package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/oklog/ulid/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/service"
)

var (
	errGroupConflict = fmt.Errorf("%w: scenario is in two groups", service.ErrGroup)
	// errGroupName reports a group name that godog's tag filter would read as an expression.
	errGroupName = fmt.Errorf("%w: invalid name", service.ErrGroup)
)

// syntaxErrorLine is a line of gherkin's error message that names a "(line:column): " of the file.
var syntaxErrorLine = regexp.MustCompile(`^\((\d+):\d+\): `)

type featureParser struct {
	tracer trace.Tracer
}

func newFeatureParser(tracer trace.Tracer) service.FeatureParser {
	return &featureParser{tracer: tracer}
}

// Parse names the file in a syntax error; the closed vocabulary is not checked yet.
func (p *featureParser) Parse(ctx context.Context, src service.Source) (service.FeatureFile, error) {
	feature, err := p.parse(ctx, src)
	if err != nil {
		return service.FeatureFile{}, err
	}
	feature.Groups, err = p.groupsOf(feature.Pickles)
	return feature, err
}

func (p *featureParser) parse(ctx context.Context, src service.Source) (feature service.FeatureFile, err error) {
	_, span := p.tracer.Start(ctx, "parse", trace.WithAttributes(attribute.String("sauron.feature.path", src.Path)))
	defer func() { telemetry.End(span, err) }()
	content, err := os.ReadFile(src.Path)
	if err != nil {
		return service.FeatureFile{}, fmt.Errorf("parser: %w", err)
	}
	newID := func() string { return ulid.Make().String() }
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return service.FeatureFile{}, p.syntaxError(src.Path, err)
	}
	pickles := gherkin.Pickles(*doc, src.Path, newID)
	feature = service.FeatureFile{ID: newID(), Source: src, Contents: content, Pickles: pickles}
	if doc.Feature != nil {
		feature.Name = doc.Feature.Name
		feature.Description = p.descriptionOf(doc.Feature.Description)
	}
	feature.Keywords, feature.Lines = p.stepsOf(doc, pickles)
	return feature, nil
}

// syntaxError splits gherkin's message, whose types are unexported, into one error per line
// it names.
func (p *featureParser) syntaxError(path string, err error) error {
	var errs []error
	for line := range strings.SplitSeq(err.Error(), "\n") {
		m := syntaxErrorLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.ParseInt(m[1], 10, 64)
		errs = append(errs, &service.LineError{Line: n, Err: fmt.Errorf("parser: %s: %s", path, line)})
	}
	if len(errs) == 0 {
		return &service.LineError{Err: fmt.Errorf("parser: %s: %w", path, err)}
	}
	return errors.Join(errs...)
}

func (p *featureParser) descriptionOf(description string) string {
	lines := strings.Split(strings.TrimSpace(description), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.Join(lines, "\n")
}

// stepsOf gives each pickle step the keyword and the line of the step it was made from: the
// first of its AST node ids, the others being an outline's row.
func (p *featureParser) stepsOf(doc *messages.GherkinDocument, pickles []*messages.Pickle) (keywords map[string]string, lines map[string]int64) {
	written := p.writtenSteps(doc)
	keywords, lines = map[string]string{}, map[string]int64{}
	for _, p := range pickles {
		for _, s := range p.Steps {
			step := written[s.AstNodeIds[0]]
			if step == nil {
				continue
			}
			keywords[s.Id] = strings.TrimSpace(step.Keyword)
			if step.Location != nil {
				lines[s.Id] = step.Location.Line
			}
		}
	}
	return keywords, lines
}

// writtenSteps is each step of doc by AST node id: the backgrounds' and the scenarios', a
// rule's included.
func (p *featureParser) writtenSteps(doc *messages.GherkinDocument) map[string]*messages.Step {
	written := map[string]*messages.Step{}
	keep := func(background *messages.Background, scenario *messages.Scenario) {
		var steps []*messages.Step
		switch {
		case background != nil:
			steps = background.Steps
		case scenario != nil:
			steps = scenario.Steps
		}
		for _, s := range steps {
			written[s.Id] = s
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
func (fp *featureParser) groupsOf(pickles []*messages.Pickle) (map[string]string, error) {
	groups := map[string]string{}
	var errs []error
	for _, p := range pickles {
		g, err := fp.groupOf(p)
		if err != nil {
			errs = append(errs, &service.LineError{Line: service.Pickle{Pickle: p}.Line(), Err: err})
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
func (*featureParser) groupOf(p *messages.Pickle) (string, error) {
	var groups []string
	for _, t := range p.Tags {
		name, ok := strings.CutPrefix(t.Name, service.GroupTagPrefix)
		if !ok {
			continue
		}
		if strings.ContainsAny(name, ",~") || strings.Contains(name, "&&") {
			return "", fmt.Errorf("%w: %s:%d: %s: no ',', '~' or '&&'", errGroupName, p.Uri, service.Pickle{Pickle: p}.Line(), t.Name)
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
	return "", fmt.Errorf("%w: %s:%d: %s", errGroupConflict, p.Uri, service.Pickle{Pickle: p}.Line(), strings.Join(tags, " and "))
}
