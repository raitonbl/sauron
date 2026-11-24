package service

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
)

const serialTag = "@serial"

// splitScenarios cuts a feature file into what runs as one pool task: each scenario alone,
// or every scenario in order when the feature is tagged @serial. A scenario's part is the
// file with every other scenario, and every other row of its examples, blanked: godog
// parses it to that one pickle, on the lines it was written on.
func splitScenarios(f Feature) ([]Feature, error) {
	newID := (&messages.Incrementing{}).NewId
	doc, err := gherkin.ParseGherkinDocument(bytes.NewReader(f.Contents), newID)
	if err != nil {
		return nil, fmt.Errorf("execution: %s: %w", f.Source.Path, err)
	}
	pickles := gherkin.Pickles(*doc, f.Source.Path, newID)
	switch {
	case len(pickles) == 0:
		return nil, nil
	case slices.ContainsFunc(doc.Feature.Tags, func(t *messages.Tag) bool { return t.Name == serialTag }):
		return []Feature{{Source: f.Source, Contents: f.Contents, Pickles: pickles}}, nil
	}
	lines := strings.SplitAfter(string(f.Contents), "\n")
	scenarios := spans(doc.Feature, int64(len(lines))+1)
	parts := make([]Feature, 0, len(pickles))
	for _, p := range pickles {
		parts = append(parts, Feature{Source: f.Source, Contents: only(lines, scenarios, p), Pickles: []*messages.Pickle{p}})
	}
	return parts, nil
}

// span is the lines [from, to) of a scenario: from its first tag to the next scenario or
// rule, or the end of the file.
type span struct {
	from, to int64
	scenario *messages.Scenario
}

func spans(f *messages.Feature, end int64) []span {
	var out []span
	for _, c := range f.Children {
		switch {
		case c.Scenario != nil:
			out = append(out, span{scenario: c.Scenario, from: start(c.Scenario.Location, c.Scenario.Tags)})
		case c.Rule != nil:
			out = append(out, span{from: start(c.Rule.Location, c.Rule.Tags)})
			for _, rc := range c.Rule.Children {
				if rc.Scenario != nil {
					out = append(out, span{scenario: rc.Scenario, from: start(rc.Scenario.Location, rc.Scenario.Tags)})
				}
			}
		}
	}
	for i := range out {
		out[i].to = end
		if i+1 < len(out) {
			out[i].to = out[i+1].from
		}
	}
	return out
}

func start(keyword *messages.Location, tags []*messages.Tag) int64 {
	if len(tags) > 0 {
		return tags[0].Location.Line
	}
	return keyword.Line
}

// only keeps p's scenario, and of its examples only p's row: a pickle's first AST node is
// its scenario, the last its row.
func only(lines []string, spans []span, p *messages.Pickle) []byte {
	out := slices.Clone(lines)
	for _, s := range spans {
		switch {
		case s.scenario == nil:
		case s.scenario.Id != p.AstNodeIds[0]:
			blank(out, s.from, s.to)
		default:
			blankRows(out, s.scenario, p.AstNodeIds[len(p.AstNodeIds)-1])
		}
	}
	return []byte(strings.Join(out, ""))
}

func blankRows(lines []string, scenario *messages.Scenario, keep string) {
	for _, examples := range scenario.Examples {
		for _, row := range examples.TableBody {
			if row.Id != keep {
				blank(lines, row.Location.Line, row.Location.Line+1)
			}
		}
	}
}

// blank empties the lines [from, to), counted from 1, and keeps their line endings.
func blank(lines []string, from, to int64) {
	for line := from; line < to; line++ {
		lines[line-1] = ending(lines[line-1])
	}
}

func ending(line string) string {
	if strings.HasSuffix(line, "\r\n") {
		return "\r\n"
	}
	if strings.HasSuffix(line, "\n") {
		return "\n"
	}
	return ""
}
