package service

import (
	"regexp"
	"strings"

	messages "github.com/cucumber/messages/go/v34"
)

const PresetTagPrefix = "@sauron_preset_"

var presetNamePattern = regexp.MustCompile(`^[a-z0-9_]+$`)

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
