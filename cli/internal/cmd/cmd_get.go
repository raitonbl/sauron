package cmd

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// What get prints: a table, wider with -o wide, one kind/name per line, or the API's own representation.
var listFormats = []components.Format{components.FormatTable, components.FormatWide, components.FormatName, components.FormatJSON, components.FormatYAML}

func newGetCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "get",
		Short: "List projects, executions, features, scenarios, groups, presets or plugins of a running Sauron, or the vocabulary",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(
		newGetProjectsCmd(build),
		newGetExecutionsCmd(build),
		newGetFeaturesCmd(build),
		newGetScenariosCmd(build),
		newGetGroupsCmd(build),
		newGetPresetsCmd(build),
		newGetPluginsCmd(build),
		newGetVocabularyCmd(build),
		newGetSentencesCmd(build),
		newGetTypesCmd(build),
	)
	return c
}

func newGetProjectsCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags readFlags
		watch bool
	)
	c := &cobra.Command{
		Use:     "projects",
		Aliases: []string{"project", "proj"},
		Short:   "List the projects of Sauron's home",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				return r.repeat(ctx, watch, "", func(ctx context.Context) error {
					items, err := r.client.Projects(ctx)
					if err != nil {
						return err
					}
					return r.list("project", projectsTable(items, time.Now()), names(items, func(p client.Project) string { return p.Name }), raws(items))
				})
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindWatch(c, &watch)
	return c
}

func newGetExecutionsCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags    readFlags
		project  string
		selected string
		watch    bool
	)
	c := &cobra.Command{
		Use:     "executions",
		Aliases: []string{"execution", "ex"},
		Short:   "List the executions, newest first, of one project or of all",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sel, err := parseSelector(selected, "status")
			if err != nil {
				return err
			}
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				return r.repeat(ctx, watch, "", func(ctx context.Context) error {
					items, err := r.client.Executions(ctx, project)
					if err != nil {
						return err
					}
					items = filter(items, func(e client.Execution) bool { return sel.matchesState("status", e.State) })
					slices.SortStableFunc(items, func(a, b client.Item[client.Execution]) int {
						return b.Value.CreationDate.Compare(a.Value.CreationDate)
					})
					r.now = time.Now()
					return r.list("execution", executionsTable(items, project == "", r), names(items, func(e client.Execution) string { return e.Name }), raws(items))
				})
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindWatch(c, &watch)
	bindProject(c, &project)
	bindSelector(c, &selected, "status=")
	return c
}

func newGetFeaturesCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags       readFlags
		project, ex string
		tests       []string
		selected    string
		watch       bool
	)
	c := &cobra.Command{
		Use:     "features",
		Aliases: []string{"feature", "ft"},
		Short:   "List the feature files of an execution",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sel, err := parseSelector(selected, "status")
			if err != nil {
				return err
			}
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				e, err := r.execution(ctx, project, ex)
				if err != nil {
					return err
				}
				return r.repeat(ctx, watch, e.Value.ID, func(ctx context.Context) error {
					items, err := r.client.Features(ctx, e.Value.ID)
					if err != nil {
						return err
					}
					items = filter(items, func(f client.Feature) bool {
						return testFilter(tests).matches(f.Path, "") && sel.matchesState("status", f.State)
					})
					r.now = time.Now()
					return r.list("feature", featuresTable(items, r), names(items, func(f client.Feature) string { return f.Path }), raws(items))
				})
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindWatch(c, &watch)
	bindProject(c, &project)
	bindExecution(c, &ex)
	bindTests(c, &tests)
	bindSelector(c, &selected, "status=")
	return c
}

func newGetScenariosCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags       readFlags
		project, ex string
		tests       []string
		selected    string
		watch       bool
	)
	c := &cobra.Command{
		Use:     "scenarios",
		Aliases: []string{"scenario", "sc"},
		Short:   "List the scenarios of an execution, in their groups' order",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			sel, err := parseSelector(selected, "group", "tag", "status", "feature")
			if err != nil {
				return err
			}
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				e, err := r.execution(ctx, project, ex)
				if err != nil {
					return err
				}
				return r.repeat(ctx, watch, e.Value.ID, func(ctx context.Context) error {
					features, err := r.client.Features(ctx, e.Value.ID)
					if err != nil {
						return err
					}
					items, err := r.client.Scenarios(ctx, e.Value.ID)
					if err != nil {
						return err
					}
					rows := scenarioRows(items, features)
					rows = slices.DeleteFunc(rows, func(row scenarioRow) bool {
						s := row.item.Value
						return !testFilter(tests).matches(row.feature.Path, s.Name) ||
							!sel.matches("group", cmp.Or(s.ExecutionGroup, components.None)) ||
							!sel.matches("tag", tagValues(s.Tag)...) ||
							!sel.matchesState("status", s.State) ||
							!sel.matches("feature", row.feature.Path, row.feature.Name)
					})
					r.now = time.Now()
					return r.list("scenario", scenariosTable(rows, r), scenarioNames(rows), scenarioRaws(rows))
				})
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindWatch(c, &watch)
	bindProject(c, &project)
	bindExecution(c, &ex)
	bindTests(c, &tests)
	bindSelector(c, &selected, "group=, tag=, status=, feature=")
	return c
}

func newGetGroupsCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags       readFlags
		project, ex string
		watch       bool
	)
	c := &cobra.Command{
		Use:     "groups",
		Aliases: []string{"group", "grp"},
		Short:   "List the groups of an execution: what each runs now and what is next",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			formats := []components.Format{components.FormatTable, components.FormatWide, components.FormatName}
			return flags.run(c, build, formats, func(ctx context.Context, r *reader) error {
				e, err := r.execution(ctx, project, ex)
				if err != nil {
					return err
				}
				return r.repeat(ctx, watch, e.Value.ID, func(ctx context.Context) error {
					items, err := r.client.Scenarios(ctx, e.Value.ID)
					if err != nil {
						return err
					}
					groups := groupsOf(items)
					groupNames := make([]string, len(groups))
					for i, g := range groups {
						groupNames[i] = g.name
					}
					return r.list("group", groupsTable(groups, r.style), groupNames, nil)
				})
			})
		},
	}
	flags.bind(c, build, components.FormatTable, components.FormatWide, components.FormatName)
	bindWatch(c, &watch)
	bindProject(c, &project)
	bindExecution(c, &ex)
	return c
}

func newGetPresetsCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags   readFlags
		project string
	)
	c := &cobra.Command{
		Use:     "presets",
		Aliases: []string{"preset", "ps"},
		Short:   "List the presets of a project",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				items, err := r.client.Presets(ctx, project)
				if err != nil {
					return err
				}
				return r.list("preset", presetsTable(items), names(items, func(p client.Preset) string { return p.Name }), raws(items))
			})
		},
	}
	flags.bind(c, build, listFormats...)
	bindProject(c, &project)
	_ = c.MarkFlagRequired("project")
	return c
}

func newGetPluginsCmd(build config.BuildInfo) *cobra.Command {
	var flags readFlags
	c := &cobra.Command{
		Use:     "plugins",
		Aliases: []string{"plugin", "pl"},
		Short:   "List the plugins the server declares",
		Args:    cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return flags.run(c, build, listFormats, func(ctx context.Context, r *reader) error {
				items, err := r.client.Plugins(ctx)
				if err != nil {
					return err
				}
				return r.list("plugin", pluginsTable(items, r.sentences(ctx)), names(items, func(p client.Plugin) string { return p.ID }), raws(items))
			})
		},
	}
	flags.bind(c, build, listFormats...)
	return c
}

// -w: print again each time what is listed changes, until Ctrl+C.
func bindWatch(c *cobra.Command, watch *bool) {
	c.Flags().BoolVarP(watch, "watch", "w", false, "print the list again each time it changes, until Ctrl+C")
}

func bindProject(c *cobra.Command, project *string) {
	c.Flags().StringVarP(project, "project", "p", "", "the project, by its name in Sauron's home")
}

func bindExecution(c *cobra.Command, execution *string) {
	c.Flags().StringVarP(execution, "execution", "e", "", "the execution, by its name (with -p when two projects hold one of that name)")
	_ = c.MarkFlagRequired("execution")
}

func bindTests(c *cobra.Command, tests *[]string) {
	c.Flags().StringArrayVarP(tests, "test", "t", nil, "a feature file or folder of the project, and optionally a scenario: path[:scenario]; repeat it")
}

func bindSelector(c *cobra.Command, selected *string, keys string) {
	c.Flags().StringVarP(selected, "selector", "l", "", "the rows to keep, key=value joined with commas; the keys: "+keys)
}

func projectsTable(items []client.Item[client.Project], now time.Time) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "source"}, {Header: "ref"}, {Header: "files"}, {Header: "executions"}, {Header: "running"},
		{Header: "uri", Wide: true}, {Header: "sub-path", Wide: true}, {Header: "age"},
	}}
	for _, item := range items {
		p := item.Value
		age := ""
		if p.AddedAt != nil {
			age = components.Age(*p.AddedAt, now)
		}
		t.Rows = append(t.Rows, []string{p.Name, p.Kind, p.Ref, strconv.Itoa(p.NumberOfFeatures), strconv.Itoa(p.NumberOfExecutions), strconv.Itoa(p.NumberOfRunningExecutions), p.URI, p.SubPath, age})
	}
	return t
}

func executionsTable(items []client.Item[client.Execution], withProject bool, r *reader) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "project", Wide: !withProject}, {Header: "status"}, {Header: "passed"}, {Header: "failed"},
		{Header: "errored", Wide: true}, {Header: "cancelled", Wide: true}, {Header: "scenarios", Wide: true}, {Header: "ref", Wide: true}, {Header: "id", Wide: true},
		{Header: "duration"}, {Header: "age"},
	}}
	for _, item := range items {
		e := item.Value
		t.Rows = append(t.Rows, []string{
			e.Name, e.Project, r.status(e.State), count(e.ScenarioCount, "PASSED"), count(e.ScenarioCount, "FAILED"),
			count(e.ScenarioCount, "ERRORED"), count(e.ScenarioCount, "CANCELLED"), strconv.Itoa(e.NumberOfSelectedScenarios), e.Ref, e.ID,
			components.Elapsed(e.StartDate, e.CompletionDate, r.now), components.Age(e.CreationDate, r.now),
		})
	}
	return t
}

func featuresTable(items []client.Item[client.Feature], r *reader) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "title", Wide: true}, {Header: "preset", Wide: true}, {Header: "status"}, {Header: "scenarios"}, {Header: "passed"}, {Header: "failed"}, {Header: "duration"},
	}}
	for _, item := range items {
		f := item.Value
		total := 0
		for _, n := range f.ScenarioCount {
			total += n
		}
		t.Rows = append(t.Rows, []string{
			f.Path, f.Name, f.Preset, r.status(f.State), strconv.Itoa(total), count(f.ScenarioCount, "PASSED"), count(f.ScenarioCount, "FAILED"),
			components.Elapsed(f.StartDate, f.CompletionDate, r.now),
		})
	}
	return t
}

// A scenario, its feature file and its place in its group: 1 for the group's first, 0 in the shared pool.
type scenarioRow struct {
	item    client.Item[client.Scenario]
	feature client.Feature
	order   int
}

func scenarioRows(items []client.Item[client.Scenario], features []client.Item[client.Feature]) []scenarioRow {
	byID := make(map[string]client.Feature, len(features))
	for _, f := range features {
		byID[f.Value.ID] = f.Value
	}
	seen := map[string]int{}
	rows := make([]scenarioRow, len(items))
	for i, item := range items {
		rows[i] = scenarioRow{item: item, feature: byID[item.Value.FeatureID]}
		if g := item.Value.ExecutionGroup; g != "" {
			seen[g]++
			rows[i].order = seen[g]
		}
	}
	return rows
}

func scenariosTable(rows []scenarioRow, r *reader) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "group"}, {Header: "order"}, {Header: "feature"}, {Header: "line", Wide: true}, {Header: "preset", Wide: true},
		{Header: "steps", Wide: true}, {Header: "id", Wide: true}, {Header: "status"}, {Header: "duration"},
	}}
	for _, row := range rows {
		s := row.item.Value
		order := ""
		if row.order > 0 {
			order = strconv.Itoa(row.order)
		}
		t.Rows = append(t.Rows, []string{
			s.Name, s.ExecutionGroup, order, cmp.Or(row.feature.Name, row.feature.Path), strconv.Itoa(s.Line), s.Preset,
			strconv.Itoa(s.FinishedStepCount) + "/" + strconv.Itoa(s.StepCount), s.ID, r.status(s.State),
			components.Elapsed(s.StartDate, s.CompletionDate, r.now),
		})
	}
	return t
}

func scenarioNames(rows []scenarioRow) []string {
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row.item.Value.Name
	}
	return out
}

func scenarioRaws(rows []scenarioRow) []jsontext.Value {
	out := make([]jsontext.Value, len(rows))
	for i, row := range rows {
		out[i] = row.item.Raw
	}
	return out
}

// One group of an execution, as the web app's queue shows it; the shared pool's name is empty.
type group struct {
	name      string
	state     string
	done      int
	total     int
	now, next string
	scenarios []client.Scenario
}

// The named groups in the order their first scenario comes, then the shared pool when a scenario is in none.
func groupsOf(items []client.Item[client.Scenario]) []group {
	var named []group
	var pool *group
	index := map[string]int{}
	for _, item := range items {
		s := item.Value
		var g *group
		switch s.ExecutionGroup {
		case "":
			if pool == nil {
				pool = &group{}
			}
			g = pool
		default:
			i, ok := index[s.ExecutionGroup]
			if !ok {
				i = len(named)
				index[s.ExecutionGroup] = i
				named = append(named, group{name: s.ExecutionGroup})
			}
			g = &named[i]
		}
		g.scenarios = append(g.scenarios, s)
	}
	if pool != nil {
		named = append(named, *pool)
	}
	for i := range named {
		named[i].fold()
	}
	return named
}

// Its state, how many finished, the first running and, for a named group, the first waiting.
func (g *group) fold() {
	g.total = len(g.scenarios)
	worst := ""
	for _, s := range g.scenarios {
		switch s.State {
		case "RUNNING":
			if g.now == "" {
				g.now = s.Name
			}
		case "PENDING":
			if g.next == "" && g.name != "" {
				g.next = s.Name
			}
		default:
			g.done++
			if rank(s.State) > rank(worst) {
				worst = s.State
			}
		}
	}
	switch {
	case g.now != "":
		g.state = "RUNNING"
	case g.done < g.total:
		g.state = "PENDING"
	default:
		g.state = cmp.Or(worst, "PASSED")
	}
}

// How much a finished state weighs in its group's state: the worst one shows.
func rank(state string) int {
	return slices.Index([]string{"", "SKIPPED", "PASSED", "CANCELLED", "FAILED", "ERRORED"}, state)
}

func groupsTable(groups []group, style components.Style) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "mode"}, {Header: "status"}, {Header: "done"}, {Header: "now"}, {Header: "next"},
	}}
	for _, g := range groups {
		t.Rows = append(t.Rows, []string{g.name, modeOf(g), style.Status(g.state), strconv.Itoa(g.done) + "/" + strconv.Itoa(g.total), g.now, g.next})
	}
	return t
}

func presetsTable(items []client.Item[client.Preset]) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "tag"}, {Header: "scenarios"}, {Header: "parameters"}, {Header: "file", Wide: true},
	}}
	for _, item := range items {
		p := item.Value
		t.Rows = append(t.Rows, []string{p.Name, p.Tag, strconv.Itoa(p.NumberOfScenarios), strconv.Itoa(len(p.Parameters)), p.File})
	}
	return t
}

// A plugin's row; sentences counts the vocabulary's sentences by source, nil when it could not be read, which leaves
// the column empty.
func pluginsTable(items []client.Item[client.Plugin], sentences map[string]int) components.Table {
	t := components.Table{Columns: []components.Column{
		{Header: "name"}, {Header: "kind"}, {Header: "version"}, {Header: "sentences"}, {Header: "title", Wide: true}, {Header: "settings", Wide: true},
	}}
	for _, item := range items {
		p := item.Value
		count := ""
		if sentences != nil {
			count = strconv.Itoa(sentences[p.ID])
		}
		t.Rows = append(t.Rows, []string{p.ID, p.Kind, p.Version, count, p.Name, strconv.Itoa(len(p.Setting))})
	}
	return t
}

// Each tag as written and without its @, so tag=gitlab and tag=@gitlab select the same scenarios.
func tagValues(tags []string) []string {
	out := make([]string, 0, 2*len(tags))
	for _, t := range tags {
		out = append(out, t, strings.TrimPrefix(t, "@"))
	}
	return out
}

func count(counts map[string]int, state string) string {
	return strconv.Itoa(counts[state])
}

func filter[T any](items []client.Item[T], keep func(T) bool) []client.Item[T] {
	return slices.DeleteFunc(items, func(item client.Item[T]) bool { return !keep(item.Value) })
}

func names[T any](items []client.Item[T], nameOf func(T) string) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = nameOf(item.Value)
	}
	return out
}

func raws[T any](items []client.Item[T]) []jsontext.Value {
	out := make([]jsontext.Value, len(items))
	for i, item := range items {
		out[i] = item.Raw
	}
	return out
}
