package service

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	messages "github.com/cucumber/messages/go/v34"
)

const groupTagPrefix = "@sauron_group_"

// ErrGroupConflict reports a scenario that is in two different groups.
var ErrGroupConflict = errors.New("group: scenario is in two groups")

// ErrGroupName reports a group name that godog's tag filter would read as an expression.
var ErrGroupName = errors.New("group: invalid name")

// suiteSpec is one godog suite to run: the feature files it reads and its tag filter.
type suiteSpec struct {
	// Group is empty for the ungrouped suite.
	Group    string
	Tags     string
	Features []Feature
}

// suitePlan is the suites to run, and every feature file they read.
type suitePlan struct {
	Features []Feature
	// Ungrouped is nil when every scenario is in a group.
	Ungrouped *suiteSpec
	// Groups is sorted by group name.
	Groups []suiteSpec
}

// CheckGroups fails with ErrGroupConflict for each scenario in two groups.
func CheckGroups(f Feature) error {
	var errs []error
	for _, p := range f.Pickles {
		if _, err := groupOf(p); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// groupOf reads the group from the pickle's tags, which already hold the ones cascaded
// from the feature, rule and examples.
func groupOf(p *messages.Pickle) (string, error) {
	var groups []string
	for _, t := range p.Tags {
		name, ok := strings.CutPrefix(t.Name, groupTagPrefix)
		if !ok {
			continue
		}
		if strings.ContainsAny(name, ",~") || strings.Contains(name, "&&") {
			return "", fmt.Errorf("%w: %s:%d: %s: no ',', '~' or '&&'", ErrGroupName, p.Uri, Scenario{Pickle: p}.Line(), t.Name)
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
		tags[i] = groupTagPrefix + g
	}
	return "", fmt.Errorf("%w: %s:%d: %s", ErrGroupConflict, p.Uri, Scenario{Pickle: p}.Line(), strings.Join(tags, " and "))
}

// groupsIn lists the distinct groups of f's scenarios, "" standing for the ungrouped.
func groupsIn(f Feature) ([]string, error) {
	var groups []string
	for _, p := range f.Pickles {
		g, err := groupOf(p)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	return groups, nil
}

// planSuites splits features into the ungrouped suite and one suite per group; a file
// is in every suite that holds one of its scenarios, in path order.
func planSuites(features []Feature) (suitePlan, error) {
	sorted := slices.SortedFunc(slices.Values(features), func(a, b Feature) int {
		return strings.Compare(a.Source.Path, b.Source.Path)
	})
	byGroup := map[string][]Feature{}
	for _, f := range sorted {
		groups, err := groupsIn(f)
		if err != nil {
			return suitePlan{}, err
		}
		for _, g := range groups {
			byGroup[g] = append(byGroup[g], f)
		}
	}
	ungrouped := byGroup[""]
	delete(byGroup, "")
	var plan suitePlan
	filters := make([]string, 0, len(byGroup))
	for _, g := range slices.Sorted(maps.Keys(byGroup)) {
		filters = append(filters, "~"+groupTagPrefix+g)
		plan.Groups = append(plan.Groups, suiteSpec{Group: g, Tags: groupTagPrefix + g, Features: byGroup[g]})
	}
	if len(ungrouped) > 0 {
		plan.Ungrouped = &suiteSpec{Tags: strings.Join(filters, "&&"), Features: ungrouped}
	}
	return plan, nil
}
