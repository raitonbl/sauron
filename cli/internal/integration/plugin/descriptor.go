package plugin

import (
	"cmp"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// Descriptors gives one Descriptor per launched plugin, in alias order: nothing before the
// registry starts or after it stops.
type Descriptors func() []Descriptor

type Descriptor struct {
	Alias, Name, Description, Version string
	// Settings are nil when the graph does not resolve them (WithoutSettings).
	Settings []Setting
}

// Setting is one schema leaf that has a value, by its dotted Key. Value is a string, a
// float64, a bool or a []any of strings, and always nil when Sensitive.
type Setting struct {
	Key       string
	Value     any
	Sensitive bool
}

// No lock: launched is written only by start and stop, which the lifecycle orders before
// and after every read.
func (r *grpcRegistry) descriptors() []Descriptor {
	var out []Descriptor
	for _, p := range r.launched {
		out = append(out, Descriptor{
			Alias: p.alias, Name: p.metadata.Name, Description: p.metadata.Description, Version: p.metadata.Version,
			Settings: describeSettings(p, r.mask),
		})
	}
	return out
}

// describeSettings copies each value, so a caller cannot change the registry's, and passes
// every non-sensitive string through the mask, so a secret inside one never leaves.
func describeSettings(p launchedPlugin, mask *config.SecretMask) []Setting {
	var out []Setting
	for _, key := range leaves(p.schema, "") {
		value, ok := valueAt(p.settings, key)
		if !ok {
			continue
		}
		s := Setting{Key: key, Sensitive: attributeAt(p.schema, key).Sensitive}
		if !s.Sensitive {
			s.Value = maskedCopy(value, mask)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Setting) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

func maskedCopy(value any, mask *config.SecretMask) any {
	switch v := value.(type) {
	case string:
		return mask.Mask(v)
	case []any:
		out := slices.Clone(v)
		for i, item := range out {
			if text, ok := item.(string); ok {
				out[i] = mask.Mask(text)
			}
		}
		return out
	default:
		return v
	}
}

// valueAt is the read twin of setAt.
func valueAt(values map[string]any, path string) (any, bool) {
	names := strings.Split(path, ".")
	for _, name := range names[:len(names)-1] {
		child, ok := values[name].(map[string]any)
		if !ok {
			return nil, false
		}
		values = child
	}
	v, ok := values[names[len(names)-1]]
	return v, ok
}
