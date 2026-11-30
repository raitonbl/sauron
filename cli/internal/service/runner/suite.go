package runner

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/alitto/pond/v2"
	messages "github.com/cucumber/messages/go/v34"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// suiteRunner publishes, through s.Publish, the events of every scenario of the suite; an error is the suite's, after
// the scenarios it reached.
type suiteRunner interface {
	Run(ctx context.Context, s suite) error
}

// suite is one godog suite: the ungrouped scenarios of the run, or one group's.
type suite struct {
	// Group is the group's name, "" for the ungrouped suite.
	Group string
	// Features are the suite's feature files, in path order, each holding only the
	// suite's pickles; Tags makes godog keep the same ones.
	Features []service.FeatureFile
	Tags     string
	// Concurrency is godog's: how many of the suite's scenarios may wait for a slot at once.
	Concurrency int
	// Slots is the run's subpool: a scenario runs only while it holds one of its workers.
	Slots pond.Pool
	// Admission ends when the run admits no further scenario: on a drain, or with the run's
	// ctx. The steps and the cleanup run on the run's ctx, which a drain does not end.
	Admission context.Context
	Root      string
	Publish   func(service.Event)
	// FeaturePublisher is the run's, shared by its suites: a feature file can be in several.
	FeaturePublisher *featureEventPublisher
	// TelemetryFiles is the run's, nil when it writes no report.
	TelemetryFiles *telemetryFiles
	// Timeout bounds each scenario: its ctx has that deadline from the start of the
	// scenario until its AfterScenario hooks, which run without it so that a scenario
	// that ran out of time still cleans up. Zero means no deadline.
	Timeout time.Duration
}

// suiteSpec is one godog suite to run: the feature files it reads and its tag filter.
type suiteSpec struct {
	// Group is "" for the ungrouped suite.
	Group    string
	Tags     string
	Features []service.FeatureFile
}

// suitePlan is the suites to run, and every feature file of the run.
type suitePlan struct {
	Features []service.FeatureFile
	// Ungrouped is nil when every scenario is in a group.
	Ungrouped *suiteSpec
	// Groups is sorted by group name.
	Groups []suiteSpec
}

// planSuites splits features into the ungrouped suite and one suite per group; a file
// is in every suite that holds one of its scenarios, in path order, with only that
// suite's scenarios.
func (s *planRunner) planSuites(features []service.FeatureFile) suitePlan {
	sorted := slices.SortedFunc(slices.Values(features), func(a, b service.FeatureFile) int {
		return strings.Compare(a.Source.Path, b.Source.Path)
	})
	byGroup := map[string][]service.FeatureFile{}
	for _, f := range sorted {
		for _, g := range s.groupsIn(f) {
			byGroup[g] = append(byGroup[g], s.inGroup(f, g))
		}
	}
	ungrouped := byGroup[""]
	delete(byGroup, "")
	plan := suitePlan{Features: features}
	filters := make([]string, 0, len(byGroup))
	for _, g := range slices.Sorted(maps.Keys(byGroup)) {
		filters = append(filters, "~"+service.GroupTagPrefix+g)
		plan.Groups = append(plan.Groups, suiteSpec{Group: g, Tags: service.GroupTagPrefix + g, Features: byGroup[g]})
	}
	if len(ungrouped) > 0 {
		plan.Ungrouped = &suiteSpec{Tags: strings.Join(filters, "&&"), Features: ungrouped}
	}
	return plan
}

// groupsIn lists the distinct groups of f's scenarios, "" standing for the ungrouped.
func (s *planRunner) groupsIn(f service.FeatureFile) []string {
	var groups []string
	for _, p := range f.Pickles {
		if g := f.GroupOf(p); !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	return groups
}

func (s *planRunner) inGroup(f service.FeatureFile, group string) service.FeatureFile {
	f.Pickles = slices.DeleteFunc(slices.Clone(f.Pickles), func(p *messages.Pickle) bool { return f.GroupOf(p) != group })
	return f
}
