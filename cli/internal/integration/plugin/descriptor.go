package plugin

import (
	"cmp"
	"slices"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// No lock: launched is written only by start and stop, which the lifecycle orders before
// and after every read.
func (r *grpcRegistry) List() []service.Plugin {
	var out []service.Plugin
	for _, p := range r.launched {
		out = append(out, service.Plugin{
			Alias: p.alias, Name: p.metadata.Name, Description: p.metadata.Description, Version: p.metadata.Version,
			File:     r.plugins[p.alias].file,
			Settings: p.describeSettings(r.mask),
		})
	}
	return out
}

// describeSettings copies each value, so a caller cannot change the registry's, and passes
// every non-sensitive string through the mask, so a secret inside one never leaves.
func (p launchedPlugin) describeSettings(mask *config.SecretMask) []service.PluginSetting {
	var out []service.PluginSetting
	for _, key := range leaves(p.schema, "") {
		value, ok := p.valueAt(p.settings, key)
		if !ok {
			continue
		}
		s := service.PluginSetting{Key: key, Sensitive: attributeAt(p.schema, key).Sensitive}
		if !s.Sensitive {
			s.Value = p.maskedCopy(value, mask)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b service.PluginSetting) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

func (p launchedPlugin) maskedCopy(value any, mask *config.SecretMask) any {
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
func (p launchedPlugin) valueAt(values map[string]any, path string) (any, bool) {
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
