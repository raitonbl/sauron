package cmd

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

// What describe prints: labelled sections, or the API's own representation.
var describeFormats = []components.Format{components.FormatTable, components.FormatJSON, components.FormatYAML}

func newDescribeCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "describe",
		Short: "Show one project, execution, scenario, preset or plugin of a running Sauron in full",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(
		newDescribeProjectCmd(build),
		newDescribeExecutionCmd(build),
		newDescribeScenarioCmd(build),
		newDescribePresetCmd(build),
		newDescribePluginCmd(build),
	)
	return c
}

// A describe command: one name, the read flags, and fn, which prints what it reads.
func newDescribeResourceCmd(build config.BuildInfo, use string, aliases []string, short string, bind func(*cobra.Command), fn func(context.Context, *reader, string) error) *cobra.Command {
	var flags readFlags
	c := &cobra.Command{
		Use:     use + " <name>",
		Aliases: aliases,
		Short:   short,
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return flags.run(c, build, describeFormats, func(ctx context.Context, r *reader) error {
				return fn(ctx, r, args[0])
			})
		},
	}
	flags.bind(c, build, describeFormats...)
	if bind != nil {
		bind(c)
	}
	return c
}

func newDescribeProjectCmd(build config.BuildInfo) *cobra.Command {
	return newDescribeResourceCmd(build, "project", []string{"projects", "proj"}, "Show a project of Sauron's home", nil,
		func(ctx context.Context, r *reader, name string) error {
			p, err := r.client.Project(ctx, name)
			if err != nil {
				return err
			}
			if r.format != components.FormatTable {
				return r.document(p.Raw)
			}
			// Only the list counts the executions and names the latest.
			all, err := r.client.Projects(ctx)
			if err != nil {
				return err
			}
			if listed, err := find(all, "project", name, func(p client.Project) string { return p.Name }); err == nil {
				p.Value.NumberOfExecutions = listed.Value.NumberOfExecutions
				p.Value.NumberOfRunningExecutions = listed.Value.NumberOfRunningExecutions
				p.Value.LatestExecution = listed.Value.LatestExecution
			}
			presets, err := r.client.Presets(ctx, name)
			if err != nil {
				return err
			}
			return r.check(describeProject(r, p.Value, presets))
		})
}

func newDescribeExecutionCmd(build config.BuildInfo) *cobra.Command {
	var project string
	return newDescribeResourceCmd(build, "execution", []string{"executions", "ex"}, "Show an execution: where it stands, its values and its groups",
		func(c *cobra.Command) { bindProject(c, &project) },
		func(ctx context.Context, r *reader, name string) error {
			e, err := r.execution(ctx, project, name)
			if err != nil {
				return err
			}
			if r.format != components.FormatTable {
				return r.document(e.Raw)
			}
			scenarios, err := r.client.Scenarios(ctx, e.Value.ID)
			if err != nil {
				return err
			}
			return r.check(describeExecution(r, e.Value, scenarios))
		})
}

func newDescribeScenarioCmd(build config.BuildInfo) *cobra.Command {
	var project, ex string
	return newDescribeResourceCmd(build, "scenario", []string{"scenarios", "sc"}, "Show a scenario of an execution, with its steps as written",
		func(c *cobra.Command) { bindProject(c, &project); bindExecution(c, &ex) },
		func(ctx context.Context, r *reader, name string) error {
			e, err := r.execution(ctx, project, ex)
			if err != nil {
				return err
			}
			s, err := r.scenario(ctx, e.Value.ID, name)
			if err != nil {
				return err
			}
			if r.format != components.FormatTable {
				return r.document(s.Raw)
			}
			features, err := r.client.Features(ctx, e.Value.ID)
			if err != nil {
				return err
			}
			all, err := r.client.Scenarios(ctx, e.Value.ID)
			if err != nil {
				return err
			}
			return r.check(describeScenario(r, s.Value, scenarioRows(all, features)))
		})
}

func newDescribePresetCmd(build config.BuildInfo) *cobra.Command {
	var project string
	return newDescribeResourceCmd(build, "preset", []string{"presets", "ps"}, "Show a preset of a project: its values and the scenarios it reaches",
		func(c *cobra.Command) { bindProject(c, &project); _ = c.MarkFlagRequired("project") },
		func(ctx context.Context, r *reader, name string) error {
			all, err := r.client.Presets(ctx, project)
			if err != nil {
				return err
			}
			p, err := find(all, "preset", name, func(p client.Preset) string { return p.Name })
			if err != nil {
				return err
			}
			if r.format != components.FormatTable {
				return r.document(p.Raw)
			}
			scenarios, err := r.client.PresetScenarios(ctx, project, name)
			if err != nil {
				return err
			}
			return r.check(describePreset(r, p.Value, scenarios))
		})
}

func newDescribePluginCmd(build config.BuildInfo) *cobra.Command {
	return newDescribeResourceCmd(build, "plugin", []string{"plugins", "pl"}, "Show a plugin the server declares, with its settings", nil,
		func(ctx context.Context, r *reader, name string) error {
			all, err := r.client.Plugins(ctx)
			if err != nil {
				return err
			}
			p, err := find(all, "plugin", name, func(p client.Plugin) string { return p.ID })
			if err != nil {
				return err
			}
			if r.format != components.FormatTable {
				return r.document(p.Raw)
			}
			return r.check(describePlugin(r, p.Value))
		})
}

// The API's representation of one resource, as -o json or -o yaml prints it.
func (r *reader) document(raw jsontext.Value) error {
	return r.check(components.WriteDocument(r.out, r.format, raw))
}

func describeProject(r *reader, p client.Project, presets []client.Item[client.Preset]) error {
	latest := ""
	if e := p.LatestExecution; e != nil {
		latest = e.Name + "   " + r.status(e.State) + "   " + components.Age(e.CreationDate, r.now) + " ago"
	}
	fields := []components.Field{
		{Label: "Name", Value: p.Name},
		{Label: "Description", Value: p.Description},
		{Label: "Source", Value: projectSource(p)},
		{Label: "Sub-path", Value: p.SubPath},
		{Label: "Folder", Value: p.Path},
		{Label: "Files", Value: strconv.Itoa(p.NumberOfFeatures)},
		{Label: "Tags", Value: strings.Join(p.Tags, " ")},
		{Label: "Added", Value: ago(p.AddedAt, r.now)},
		{Label: "Executions", Value: fmt.Sprintf("%d, %d running", p.NumberOfExecutions, p.NumberOfRunningExecutions)},
		{Label: "Latest", Value: latest},
		{Label: "Presets", Value: strings.Join(names(presets, func(p client.Preset) string { return p.Name }), " ")},
	}
	return components.WriteFields(r.out, fields)
}

func describeExecution(r *reader, e client.Execution, scenarios []client.Item[client.Scenario]) error {
	errorText := e.Error
	if e.ErrorCode != "" {
		errorText = e.ErrorCode + ": " + errorText
	}
	fields := []components.Field{
		{Label: "Name", Value: e.Name},
		{Label: "Id", Value: e.ID},
		{Label: "Project", Value: e.Project},
		{Label: "Description", Value: e.Description},
		{Label: "Status", Value: r.status(e.State)},
		{Label: "Error", Value: errorText},
		{Label: "Source", Value: source("", e.Path, e.Ref, e.Commit)},
		{Label: "Scope", Value: fmt.Sprintf("%d files, %d scenarios", e.NumberOfFeatures, e.NumberOfSelectedScenarios)},
		{Label: "Created", Value: components.Age(e.CreationDate, r.now) + " ago"},
		{Label: "Duration", Value: components.Elapsed(e.StartDate, e.CompletionDate, r.now)},
		{Label: "Scenarios", Value: counts(e.ScenarioCount)},
		{Label: "Concurrency", Value: strconv.Itoa(e.MaximumConcurrency)},
		{Label: "Parameters", Value: pairs(e.Parameters)},
		{Label: "Tags", Value: strings.Join(e.Tags, " ")},
		{Label: "Report", Value: e.ReportDirectory},
	}
	for _, name := range slices.Sorted(maps.Keys(e.PresetParameters)) {
		fields = append(fields, components.Field{Label: "Preset " + name, Value: pairs(e.PresetParameters[name])})
	}
	if err := components.WriteFields(r.out, fields); err != nil {
		return err
	}
	if len(scenarios) == 0 {
		return nil
	}
	if err := components.WriteSection(r.out, "Groups"); err != nil {
		return err
	}
	return groupsTable(groupsOf(scenarios), r.style).Write(r.out, false)
}

func describeScenario(r *reader, s client.Scenario, all []scenarioRow) error {
	var row scenarioRow
	inGroup := 0
	for _, candidate := range all {
		if candidate.item.Value.ID == s.ID {
			row = candidate
		}
		if s.ExecutionGroup != "" && candidate.item.Value.ExecutionGroup == s.ExecutionGroup {
			inGroup++
		}
	}
	grp := ""
	if s.ExecutionGroup != "" {
		grp = fmt.Sprintf("%s (%d of %d)", s.ExecutionGroup, row.order, inGroup)
	}
	status := r.status(s.State)
	if s.CurrentStep != nil {
		status += fmt.Sprintf("   step %d of %d", s.CurrentStep.Index+1, s.StepCount)
	}
	fields := []components.Field{
		{Label: "Name", Value: s.Name},
		{Label: "Id", Value: s.ID},
		{Label: "Feature", Value: cmp.Or(row.feature.Name, row.feature.Path)},
		{Label: "File", Value: fmt.Sprintf("%s:%d", row.feature.Path, s.Line)},
		{Label: "Group", Value: grp},
		{Label: "Status", Value: status},
		{Label: "Reason", Value: s.Reason},
		{Label: "Error", Value: s.Error},
		{Label: "Tags", Value: strings.Join(s.Tag, " ")},
		{Label: "Preset", Value: s.Preset},
		{Label: "Duration", Value: components.Elapsed(s.StartDate, s.CompletionDate, r.now)},
	}
	if err := components.WriteFields(r.out, fields); err != nil {
		return err
	}
	if len(s.Step) == 0 {
		return nil
	}
	if err := components.WriteSection(r.out, "Steps"); err != nil {
		return err
	}
	return stepsTable(s.Step, r).Write(r.out, false)
}

// A step's state, its sentence, how long it took, and why it did not pass.
func stepsTable(steps []client.Step, r *reader) components.Table {
	t := components.Table{Columns: []components.Column{{Header: "status"}, {Header: "step"}, {Header: "duration"}, {Header: "error"}}}
	for _, s := range steps {
		duration := ""
		if s.Duration != nil {
			duration = components.Duration(time.Duration(*s.Duration) * time.Millisecond)
		}
		why := stepError(s)
		state := ""
		if s.State != "" {
			state = r.status(s.State)
		}
		t.Rows = append(t.Rows, []string{state, s.Keyword + " " + s.Text, duration, why})
	}
	return t
}

func describePreset(r *reader, p client.Preset, scenarios []client.Item[client.PresetScenario]) error {
	fields := []components.Field{
		{Label: "Name", Value: p.Name},
		{Label: "File", Value: p.File},
		{Label: "Tag", Value: p.Tag},
		{Label: "Scenarios", Value: strconv.Itoa(p.NumberOfScenarios)},
	}
	if err := components.WriteFields(r.out, fields); err != nil {
		return err
	}
	if len(p.Parameters) > 0 {
		values := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "value"}, {Header: "resolved"}}}
		for _, v := range p.Parameters {
			values.Rows = append(values.Rows, []string{v.Name, v.Value, v.ResolvedValue})
		}
		if err := components.WriteSection(r.out, "Parameters"); err != nil {
			return err
		}
		if err := values.Write(r.out, false); err != nil {
			return err
		}
	}
	if len(scenarios) == 0 {
		return nil
	}
	reached := components.Table{Columns: []components.Column{{Header: "name"}, {Header: "file"}}}
	for _, s := range scenarios {
		reached.Rows = append(reached.Rows, []string{s.Value.Name, fmt.Sprintf("%s:%d", s.Value.Path, s.Value.Line)})
	}
	if err := components.WriteSection(r.out, "Reaches"); err != nil {
		return err
	}
	return reached.Write(r.out, false)
}

func describePlugin(r *reader, p client.Plugin) error {
	fields := []components.Field{
		{Label: "Name", Value: p.ID},
		{Label: "Title", Value: p.Name},
		{Label: "Kind", Value: p.Kind},
		{Label: "Version", Value: p.Version},
	}
	if err := components.WriteFields(r.out, fields); err != nil {
		return err
	}
	if len(p.Setting) == 0 {
		return nil
	}
	if err := components.WriteSection(r.out, "Settings"); err != nil {
		return err
	}
	return settingsTable(p.Setting).Write(r.out, false)
}

// One row per key; a sensitive key shows <sensitive>, never a value.
func settingsTable(entries []client.SettingEntry) components.Table {
	t := components.Table{Columns: []components.Column{{Header: "key"}, {Header: "value"}}}
	for _, e := range entries {
		value := ""
		switch {
		case e.Sensitive:
			value = "<sensitive>"
		case e.Value != nil:
			value = settingValue(e.Value)
		}
		t.Rows = append(t.Rows, []string{e.Key, value})
	}
	return t
}

// local, or git and the URI at its ref.
func projectSource(p client.Project) string {
	if p.Kind != "git" {
		return p.Kind
	}
	return "git " + source("", p.URI, p.Ref, "")
}

// A value as the configuration file would hold it: a JSON number with no exponent.
func settingValue(v any) string {
	if f, ok := v.(float64); ok {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return fmt.Sprint(v)
}

// Where a project or an execution reads its files: a folder, or a Git URI at a ref and commit.
func source(kind, path, ref, commit string) string {
	if kind == "local" || (ref == "" && commit == "") {
		return path
	}
	at := ref
	if commit != "" {
		at = strings.TrimSpace(ref + " at " + commit[:min(len(commit), 7)])
	}
	return path + " (" + at + ")"
}

func ago(t *time.Time, now time.Time) string {
	if t == nil {
		return ""
	}
	return components.Age(*t, now) + " ago"
}

// The counts that are not zero, worst first: "2 failed, 14 passed, 3 running".
func counts(byState map[string]int) string {
	var parts []string
	for _, state := range []string{"ERRORED", "FAILED", "CANCELLED", "PASSED", "SKIPPED", "RUNNING", "PENDING"} {
		if n := byState[state]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, strings.ToLower(components.StatusWord(state))))
		}
	}
	return strings.Join(parts, ", ")
}

// key=value pairs in key order, two spaces apart.
func pairs(values map[string]string) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(values)) {
		parts = append(parts, k+"="+values[k])
	}
	return strings.Join(parts, "  ")
}

// Why a step did not pass: its error, and what it expected and got when it compared them.
func stepError(s client.Step) string {
	if s.Expected == "" && s.Actual == "" {
		return s.Error
	}
	return strings.TrimSpace(s.Error + fmt.Sprintf(" (expected %q, got %q)", s.Expected, s.Actual))
}
