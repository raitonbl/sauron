package report

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	gherkin "github.com/cucumber/gherkin/go/v42"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// The run's errors, as the runner words them.
var (
	errDrained = errors.New("runner: run drained")
	errNoSteps = errors.New("runner: scenario has no steps")
)

// As service/discovery does: the feature's name, each scenario in the group of its group tag, each step with its
// keyword and line as written. Its ids count from 1.
func parseFeature(t testing.TB, path, content string) model.FeatureFile {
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
	feature := model.FeatureFile{
		Name: doc.Feature.Name, Source: model.FeatureSource{Path: path}, Contents: []byte(content), Pickles: gherkin.Pickles(*doc, path, newID),
		GroupByPickleID: map[string]string{}, KeywordByStepID: map[string]string{}, LineByStepID: map[string]int64{},
	}
	for _, p := range feature.Pickles {
		for _, tag := range p.Tags {
			if g, ok := strings.CutPrefix(tag.Name, service.GroupTagPrefix); ok {
				feature.GroupByPickleID[p.Id] = g
			}
		}
		for _, s := range p.Steps {
			step := written[s.AstNodeIds[0]]
			feature.KeywordByStepID[s.Id] = strings.TrimSpace(step.Keyword)
			feature.LineByStepID[s.Id] = step.Location.Line
		}
	}
	return feature
}

// Gives the feature and its scenarios fixed ULIDs, so the report files can be compared.
func plannedFeature(t testing.TB, path, content, id string, scenarioIDs ...string) model.FeatureFile {
	t.Helper()
	f := parseFeature(t, path, content)
	require.Len(t, f.Pickles, len(scenarioIDs))
	f.ID = id
	groups := map[string]string{}
	for i, p := range f.Pickles {
		if g, ok := f.GroupByPickleID[p.Id]; ok {
			groups[scenarioIDs[i]] = g
		}
		p.Id = scenarioIDs[i]
	}
	f.GroupByPickleID = groups
	return f
}

// Mirrors the runner's planning: every feature and its scenarios, in the order written.
func featuresAndScenariosOf(features []model.FeatureFile) ([]model.Feature, []model.Scenario) {
	plannedFeatures := make([]model.Feature, 0, len(features))
	var planned []model.Scenario
	for _, f := range features {
		plannedFeatures = append(plannedFeatures, model.Feature{ID: f.ID, Name: f.Name, Description: f.Description, Source: f.Source})
		for _, p := range f.Pickles {
			keywords := make([]string, 0, len(p.Steps))
			lines := make([]int64, 0, len(p.Steps))
			for _, step := range p.Steps {
				keywords = append(keywords, f.KeywordOf(step))
				lines = append(lines, f.LineOf(step))
			}
			planned = append(planned, model.Scenario{
				Pickle: model.SourcedPickle{Source: f.Source, Pickle: p}, FeatureID: f.ID, Group: f.GroupOf(p), StepKeywords: keywords, StepLines: lines,
			})
		}
	}
	dirs := NewScenarioDirectories("", planned)
	for i := range planned {
		planned[i].Directory = dirs.RelativeOf(planned[i].Pickle)
	}
	return plannedFeatures, planned
}

func plannedScenariosOf(features []model.FeatureFile) []model.Scenario {
	_, planned := featuresAndScenariosOf(features)
	return planned
}

// A closed stream of events, as a bus hands them to a subscriber.
func envelopesOf(events ...model.Event) <-chan event.Envelope[model.Event] {
	ch := make(chan event.Envelope[model.Event], len(events))
	for _, e := range events {
		ch <- event.Envelope[model.Event]{Event: e}
	}
	close(ch)
	return ch
}
