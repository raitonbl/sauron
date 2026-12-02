package runner

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// An error is the suite's own, returned after the events of the scenarios it reached.
type suiteRunner interface {
	Run(ctx context.Context, s suite) error
}

// One godog suite: the ungrouped scenarios of the run, or one group's.
type suite struct {
	// The run's, as its plan names them.
	ExecutionID, ExecutionName string
	// The group's name, "" for the ungrouped suite.
	Group string
	// In path order, each holding only the suite's pickles; the tag filter makes godog keep the same ones.
	Features  []model.FeatureFile
	TagFilter string
	// Godog's: how many of the suite's scenarios may wait for a slot at once.
	Concurrency int
	Slots       pond.Pool
	// Ends when the run admits no further scenario: on a drain, or with the run's
	// ctx. The steps and the cleanup run on the run's ctx, which a drain does not end.
	Admission        context.Context
	RunWorkDir       string
	Publish          func(model.Event)
	FeaturePublisher *featureEventPublisher
	// The run's, nil when it writes no report.
	TelemetryFiles *telemetryFiles
	// Each scenario's ctx has this deadline from its start until its AfterScenario hooks, which run without it so that
	// a scenario that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

type suiteSpec struct {
	Group     string
	TagFilter string
	Features  []model.FeatureFile
}

type suitePlan struct {
	Features []model.FeatureFile
	// Nil when every scenario is in a group.
	Ungrouped *suiteSpec
	// Sorted by group name.
	Groups []suiteSpec
}

// A file is in every suite that holds one of its scenarios, in path order, with only that suite's scenarios.
func (s *planRunner) planSuites(features []model.FeatureFile) suitePlan {
	sorted := slices.SortedFunc(slices.Values(features), func(a, b model.FeatureFile) int {
		return strings.Compare(a.Source.Path, b.Source.Path)
	})
	byGroup := map[string][]model.FeatureFile{}
	for _, f := range sorted {
		for _, g := range s.groupsIn(f) {
			byGroup[g] = append(byGroup[g], s.restrictedToGroup(f, g))
		}
	}
	ungrouped := byGroup[""]
	delete(byGroup, "")
	plan := suitePlan{Features: features}
	filters := make([]string, 0, len(byGroup))
	for _, g := range slices.Sorted(maps.Keys(byGroup)) {
		filters = append(filters, "~"+service.GroupTagPrefix+g)
		plan.Groups = append(plan.Groups, suiteSpec{Group: g, TagFilter: service.GroupTagPrefix + g, Features: byGroup[g]})
	}
	if len(ungrouped) > 0 {
		plan.Ungrouped = &suiteSpec{TagFilter: strings.Join(filters, "&&"), Features: ungrouped}
	}
	return plan
}

func (s *planRunner) groupsIn(f model.FeatureFile) []string {
	var groups []string
	for _, p := range f.Pickles {
		if g := f.GroupOf(p); !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	return groups
}

func (s *planRunner) restrictedToGroup(f model.FeatureFile, group string) model.FeatureFile {
	f.Pickles = slices.DeleteFunc(slices.Clone(f.Pickles), func(p *messages.Pickle) bool { return f.GroupOf(p) != group })
	return f
}
