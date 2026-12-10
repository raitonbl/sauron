package discovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/oklog/ulid/v2"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/raitonbl/sauron/cli/internal/app/telemetry"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

var (
	errGroupConflict = fmt.Errorf("%w: scenario is in two groups", service.ErrGroupTag)
	// godog's tag filter would read such a name as an expression.
	errInvalidGroupName = fmt.Errorf("%w: invalid name", service.ErrGroupTag)
)

// gherkin's error message carries one "(line:column): " per line.
var syntaxErrorLinePattern = regexp.MustCompile(`^\((\d+):\d+\): `)

type featureParser struct {
	tracer trace.Tracer
}

func newFeatureParser(tracer trace.Tracer) service.FeatureParser {
	return &featureParser{tracer: tracer}
}

func (p *featureParser) Parse(ctx context.Context, src model.FeatureSource) (model.FeatureFile, error) {
	feature, err := p.parse(ctx, src)
	if err != nil {
		return model.FeatureFile{}, err
	}
	feature.GroupByPickleID, err = p.groupsOf(feature.Pickles)
	return feature, err
}

func (p *featureParser) parse(ctx context.Context, src model.FeatureSource) (feature model.FeatureFile, err error) {
	_, span := p.tracer.Start(ctx, "parse", trace.WithAttributes(attribute.String("sauron.feature.path", src.Path)))
	defer func() { telemetry.End(span, err) }()
	content, err := p.read(src)
	if err != nil {
		return model.FeatureFile{}, err
	}
	newID := func() string { return ulid.Make().String() }
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(content), newID)
	if err != nil {
		return model.FeatureFile{}, p.syntaxError(src.Path, err)
	}
	pickles := gherkin.Pickles(*doc, src.Path, newID)
	feature = model.FeatureFile{ID: newID(), Source: src, Contents: content, Pickles: pickles}
	if doc.Feature != nil {
		feature.Name = doc.Feature.Name
		feature.Preset = service.PresetOfFeature(doc.Feature)
		feature.Description = p.descriptionOf(doc.Feature.Description)
	}
	feature.KeywordByStepID, feature.LineByStepID = p.stepKeywordsAndLines(doc, pickles)
	feature.ScenarioByPickleID = p.writtenScenarios(doc, pickles)
	return feature, nil
}

// Opened non-blocking, so that a named pipe with no writer reads as empty instead of waiting for one; a named pipe
// is read (the command's tests hold a run on one), any other file that is not regular is refused.
func (p *featureParser) read(src model.FeatureSource) ([]byte, error) {
	const flag = os.O_RDONLY | syscall.O_NONBLOCK
	open := func(name string) (*os.File, error) { return os.OpenFile(name, flag, 0) }
	name := src.Path
	if src.Root != nil {
		open = func(name string) (*os.File, error) { return src.Root.OpenFile(name, flag, 0) }
		name = filepath.FromSlash(src.Name())
	}
	f, err := open(name)
	if err != nil {
		return nil, fmt.Errorf("parser: %w", err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("parser: %w", err)
	}
	switch {
	case info.Mode().Type() == os.ModeNamedPipe:
		if err := setBlocking(f); err != nil {
			return nil, fmt.Errorf("parser: %w", err)
		}
	case !info.Mode().IsRegular():
		return nil, fmt.Errorf("parser: %s: not a regular file", src.Path)
	}
	content, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("parser: %w", err)
	}
	return content, nil
}

// gherkin's error types are unexported: its message is split into one LineError per "(line:column)" it names.
func (p *featureParser) syntaxError(path string, err error) error {
	var errs []error
	for line := range strings.SplitSeq(err.Error(), "\n") {
		m := syntaxErrorLinePattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.ParseInt(m[1], 10, 64)
		errs = append(errs, &model.LineError{Line: n, Err: fmt.Errorf("parser: %s: %s", path, line)})
	}
	if len(errs) == 0 {
		return &model.LineError{Err: fmt.Errorf("parser: %s: %w", path, err)}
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

// A pickle step's first AST node id is the step as written; the others are an outline's row.
func (p *featureParser) stepKeywordsAndLines(doc *messages.GherkinDocument, pickles []*messages.Pickle) (keywords map[string]string, lines map[string]int64) {
	written := p.stepsByASTNodeID(doc)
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

func (p *featureParser) stepsByASTNodeID(doc *messages.GherkinDocument) map[string]*messages.Step {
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

// A pickle's first AST node id is its scenario's; the other is an outline's row.
func (p *featureParser) writtenScenarios(doc *messages.GherkinDocument, pickles []*messages.Pickle) map[string]model.WrittenScenario {
	written := map[string]model.WrittenScenario{}
	if doc.Feature == nil {
		return written
	}
	byNodeID := map[string]model.WrittenScenario{}
	keep := func(sc *messages.Scenario, inherited ...[]*messages.Tag) {
		if sc != nil {
			byNodeID[sc.Id] = p.writtenScenario(sc, slices.Concat(inherited...))
		}
	}
	for _, c := range doc.Feature.Children {
		keep(c.Scenario, doc.Feature.Tags)
		if c.Rule == nil {
			continue
		}
		for _, rc := range c.Rule.Children {
			keep(rc.Scenario, doc.Feature.Tags, c.Rule.Tags)
		}
	}
	for _, pickle := range pickles {
		written[pickle.Id] = byNodeID[pickle.AstNodeIds[0]]
	}
	return written
}

func (p *featureParser) writtenScenario(sc *messages.Scenario, inherited []*messages.Tag) model.WrittenScenario {
	line := lineOf(sc.Location)
	w := model.WrittenScenario{FirstLine: line, LastLine: line}
	for _, t := range slices.Concat(inherited, sc.Tags) {
		if !slices.Contains(w.Tags, t.Name) {
			w.Tags = append(w.Tags, t.Name)
		}
	}
	for _, t := range sc.Tags {
		w.FirstLine = min(w.FirstLine, lineOf(t.Location))
	}
	for _, s := range sc.Steps {
		w.LastLine = max(w.LastLine, p.lastLineOf(s))
	}
	for _, e := range sc.Examples {
		w.LastLine = max(w.LastLine, lineOf(e.Location))
		for _, row := range e.TableBody {
			w.LastLine = max(w.LastLine, lineOf(row.Location))
		}
		if e.TableHeader != nil {
			w.LastLine = max(w.LastLine, lineOf(e.TableHeader.Location))
		}
	}
	return w
}

func (p *featureParser) lastLineOf(s *messages.Step) int64 {
	last := lineOf(s.Location)
	if d := s.DocString; d != nil {
		// gherkin keeps the opening delimiter's line only: the closing one's follows the content's lines.
		last = lineOf(d.Location) + 1
		if d.Content != "" {
			last += int64(strings.Count(d.Content, "\n")) + 1
		}
	}
	if t := s.DataTable; t != nil {
		for _, row := range t.Rows {
			last = max(last, lineOf(row.Location))
		}
	}
	return last
}

func lineOf(l *messages.Location) int64 {
	if l == nil {
		return 0
	}
	return l.Line
}

func (fp *featureParser) groupsOf(pickles []*messages.Pickle) (map[string]string, error) {
	groups := map[string]string{}
	var errs []error
	for _, p := range pickles {
		g, err := fp.groupOf(p)
		if err != nil {
			errs = append(errs, &model.LineError{Line: model.SourcedPickle{Pickle: p}.Line(), Err: err})
			continue
		}
		if g != "" {
			groups[p.Id] = g
		}
	}
	return groups, errors.Join(errs...)
}

// A pickle's tags already hold those cascaded from its feature, rule and examples.
func (*featureParser) groupOf(p *messages.Pickle) (string, error) {
	var groups []string
	for _, t := range p.Tags {
		name, ok := strings.CutPrefix(t.Name, service.GroupTagPrefix)
		if !ok {
			continue
		}
		if strings.ContainsAny(name, ",~") || strings.Contains(name, "&&") {
			return "", fmt.Errorf("%w: %s:%d: %s: no ',', '~' or '&&'", errInvalidGroupName, p.Uri, model.SourcedPickle{Pickle: p}.Line(), t.Name)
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
	return "", fmt.Errorf("%w: %s:%d: %s", errGroupConflict, p.Uri, model.SourcedPickle{Pickle: p}.Line(), strings.Join(tags, " and "))
}
