package service

import (
	"regexp"
	"strings"

	messages "github.com/cucumber/messages/go/v34"
)

const PresetTagPrefix = "@sauron_preset_"

var presetNamePattern = regexp.MustCompile(`^[a-z0-9_][a-z0-9_-]*$`)

const PresetNameRule = "a preset's name holds lowercase letters, digits, underscores and dashes only, not starting with a dash"

func ValidPresetName(name string) bool {
	return presetNamePattern.MatchString(name)
}

// The preset p's nearest tag names, "" when none: a pickle's tags run from its feature's to its examples', so the
// last one is the nearest. A nil p has none.
func PresetOf(p *messages.Pickle) string {
	preset := ""
	if p == nil {
		return preset
	}
	for _, t := range p.Tags {
		if name, ok := strings.CutPrefix(t.Name, PresetTagPrefix); ok {
			preset = name
		}
	}
	return preset
}

// The preset f's own tags name, "" when none; the last one wins, as in PresetOf.
func PresetOfFeature(f *messages.Feature) string {
	preset := ""
	for _, t := range f.Tags {
		if name, ok := strings.CutPrefix(t.Name, PresetTagPrefix); ok {
			preset = name
		}
	}
	return preset
}

// As PresetOf, "" when presets holds no such name: a scenario whose tag names no preset reads the shared values.
func PresetAmong[V any](p *messages.Pickle, presets map[string]V) string {
	name := PresetOf(p)
	if _, ok := presets[name]; !ok {
		return ""
	}
	return name
}
