package model

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

const (
	ProjectKindLocal = "local"
	ProjectKindGit   = "git"
)

// What execution knows of a project. Project's service reads it from the index, the values file and, for a Git
// project, its marker; execution never reads those files itself.
type Project struct {
	// The folder's name in <home>/projects; on the command line, the name its run takes. "" for a feature file run
	// on its own.
	Name string
	Kind string
	// The folder the project is read from: in home, the command line's path, or a temporary clone.
	Path string
	// A Git project's source; empty for a local one. Commit is the pinned commit the source reads.
	URI, Ref, SubPath, Commit string
	// The marker's override when set, else the index's.
	Description string
	Tags        []string
	// The index's, as config.ReadIndex decodes them; nil without an index.
	Parameters map[string]config.Parameter
	Types      map[string]config.Type
	// The values file's, as text, by parameter name; nil without one.
	Values map[string]string
	// The names of Values the web app set, over the values file's: a Git project's.
	WebValues []string
	// By name, each preset file read without a problem; nil without one.
	Presets map[string]Preset
	// The names found, "" when absent: index.yaml or index.json, values.yaml or values.json.
	IndexFile, ValuesFile string
	// By file name: one *config.SyntaxError, or one error per problem joined. Validation reports them.
	Problems map[string]error
}

// Fills each preset as Preset.Filled does; a preset with a value fill refuses leaves Presets, and its file gets the
// problems, as a preset file that does not read. Presets and Problems are new maps: a copy of p keeps its own.
func (p *Project) FillPresets(ctx context.Context, fill func(ctx context.Context, text string) (string, error)) {
	if len(p.Presets) == 0 {
		return
	}
	presets, problems := make(map[string]Preset, len(p.Presets)), maps.Clone(p.Problems)
	for name, preset := range p.Presets {
		filled, err := preset.Filled(ctx, fill)
		if err == nil {
			presets[name] = filled
			continue
		}
		if problems == nil {
			problems = map[string]error{}
		}
		problems[preset.File] = err
	}
	p.Presets, p.Problems = presets, problems
}

// A Git project's URI, else its folder: the Report dialog's project URI and an execution's Path.
func (p Project) Location() string {
	if p.URI != "" {
		return p.URI
	}
	return p.Path
}

// Each parameter's value: a given one that is not blank, else the values file's, else the index default.
func (p Project) ParameterValues(given map[string]string) map[string]string {
	return p.parameterValues(given, nil)
}

// By preset name, each parameter's value for the scenarios tagged with it: as ParameterValues, with the preset's
// value after a given one; nil without presets.
func (p Project) PresetParameterValues(given map[string]string) map[string]map[string]string {
	if len(p.Presets) == 0 {
		return nil
	}
	out := make(map[string]map[string]string, len(p.Presets))
	for name, preset := range p.Presets {
		out[name] = p.parameterValues(given, preset.Values)
	}
	return out
}

func (p Project) parameterValues(given, preset map[string]string) map[string]string {
	out := maps.Clone(given)
	if out == nil {
		out = map[string]string{}
	}
	blank := func(name string) bool { return strings.TrimSpace(out[name]) == "" }
	for _, values := range []map[string]string{preset, p.Values} {
		for name, v := range values {
			if blank(name) && strings.TrimSpace(v) != "" {
				out[name] = v
			}
		}
	}
	for name, param := range p.Parameters {
		if blank(name) && param.Default != nil {
			out[name] = config.ValueText(param.Default)
		}
	}
	return out
}

type Preset struct {
	// <name>.preset.yaml or <name>.preset.json.
	File string
	// As text, by parameter name: what a scenario reads, filled once Filled ran.
	Values map[string]string
	// As the file holds them; nil until Filled ran.
	Raw map[string]string
}

// The preset with each value filled by fill, Raw keeping what the file holds; once filled, it is returned as is. On an
// error, naming each parameter fill refuses, the preset is returned unchanged.
func (ps Preset) Filled(ctx context.Context, fill func(ctx context.Context, text string) (string, error)) (Preset, error) {
	if ps.Raw != nil {
		return ps, nil
	}
	values := make(map[string]string, len(ps.Values))
	var errs []error
	for _, name := range slices.Sorted(maps.Keys(ps.Values)) {
		v, err := fill(ctx, ps.Values[name])
		if err != nil {
			errs = append(errs, fmt.Errorf("parameter %q: %w", name, err))
			continue
		}
		values[name] = v
	}
	if err := errors.Join(errs...); err != nil {
		return ps, err
	}
	return Preset{File: ps.File, Values: values, Raw: ps.Values}, nil
}
