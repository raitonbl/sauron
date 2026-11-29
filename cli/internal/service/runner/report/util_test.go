package report

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// The run's errors, as the runner words them.
var (
	errDrained = errors.New("executor: run drained")
	errNoSteps = errors.New("executor: scenario has no steps")
)

// parseFeature parses content as the feature file at path, as service/discovery does: the
// feature's name, each scenario in the group of its group tag, each step with its keyword and
// line as written. Its ids count from 1.
func parseFeature(t *testing.T, path, content string) service.Feature {
	t.Helper()
	var next int
	newID := func() string {
		next++
		return strconv.Itoa(next)
	}
	doc, err := gherkin.ParseGherkinDocument(strings.NewReader(content), newID)
	require.NoError(t, err)
	written := map[string]*messages.Step{}
	for _, child := range doc.Feature.Children {
		var steps []*messages.Step
		switch {
		case child.Background != nil:
			steps = child.Background.Steps
		case child.Scenario != nil:
			steps = child.Scenario.Steps
		}
		for _, s := range steps {
			written[s.Id] = s
		}
	}
	feature := service.Feature{
		Name: doc.Feature.Name, Source: service.Source{Path: path}, Contents: []byte(content), Pickles: gherkin.Pickles(*doc, path, newID),
		Groups: map[string]string{}, Keywords: map[string]string{}, Lines: map[string]int64{},
	}
	for _, p := range feature.Pickles {
		for _, tag := range p.Tags {
			if g, ok := strings.CutPrefix(tag.Name, service.GroupTagPrefix); ok {
				feature.Groups[p.Id] = g
			}
		}
		for _, s := range p.Steps {
			step := written[s.AstNodeIds[0]]
			feature.Keywords[s.Id] = strings.TrimSpace(step.Keyword)
			feature.Lines[s.Id] = step.Location.Line
		}
	}
	return feature
}

// plannedFeature parses content as the feature file at path, then gives it and its scenarios
// ids: fixed ULIDs, so the report files can be compared.
func plannedFeature(t *testing.T, path, content, id string, scenarioIDs ...string) service.Feature {
	t.Helper()
	f := parseFeature(t, path, content)
	require.Len(t, f.Pickles, len(scenarioIDs))
	f.ID = id
	groups := map[string]string{}
	for i, p := range f.Pickles {
		if g, ok := f.Groups[p.Id]; ok {
			groups[scenarioIDs[i]] = g
		}
		p.Id = scenarioIDs[i]
	}
	f.Groups = groups
	return f
}

// plannedOf is every feature of features and their scenarios, in the order written, as the
// run plans them.
func plannedOf(features []service.Feature) ([]service.PlannedFeature, []service.PlannedScenario) {
	plannedFeatures := make([]service.PlannedFeature, 0, len(features))
	var planned []service.PlannedScenario
	for _, f := range features {
		plannedFeatures = append(plannedFeatures, service.PlannedFeature{ID: f.ID, Name: f.Name, Description: f.Description, Source: f.Source})
		for _, p := range f.Pickles {
			keywords := make([]string, 0, len(p.Steps))
			lines := make([]int64, 0, len(p.Steps))
			for _, step := range p.Steps {
				keywords = append(keywords, f.KeywordOf(step))
				lines = append(lines, f.LineOf(step))
			}
			planned = append(planned, service.PlannedScenario{
				Scenario: service.Scenario{Source: f.Source, Pickle: p}, FeatureID: f.ID, Group: f.GroupOf(p), Keywords: keywords, Lines: lines,
			})
		}
	}
	dirs := NewDirectories("", planned)
	for i := range planned {
		planned[i].Directory = dirs.RelativeOf(planned[i].Scenario)
	}
	return plannedFeatures, planned
}

func plannedScenariosOf(features []service.Feature) []service.PlannedScenario {
	_, planned := plannedOf(features)
	return planned
}

// envelopesOf is a closed stream of events, as a bus hands them to a subscriber.
func envelopesOf(events ...service.Event) <-chan event.Envelope[service.Event] {
	ch := make(chan event.Envelope[service.Event], len(events))
	for _, e := range events {
		ch <- event.Envelope[service.Event]{Event: e}
	}
	close(ch)
	return ch
}
