package usecase

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

// A sensitive SettingEntry never has a value.
type SettingEntry struct {
	Key       string `json:"key"`
	Value     any    `json:"value,omitempty"`
	Sensitive bool   `json:"sensitive,omitzero"`
}

func newSettingEntry(key string, value any, sensitive bool) SettingEntry {
	if sensitive {
		return SettingEntry{Key: key, Sensitive: true}
	}
	return SettingEntry{Key: key, Value: value}
}

// Writes no value for a sensitive entry, even one built without newSettingEntry.
func (e SettingEntry) MarshalJSON() ([]byte, error) {
	type entry SettingEntry
	if e.Sensitive {
		e.Value = nil
	}
	data, err := json.Marshal(entry(e))
	if err != nil {
		return nil, fmt.Errorf("entry %s: %w", e.Key, err)
	}
	return data, nil
}

type GetConfigurationRequest struct {
	PageRequest
}

type GetConfigurationResult = Page[SettingEntry]

type getConfigurationUseCase struct {
	cfg  config.Configuration
	mask *config.SecretMask
}

func newGetConfigurationUseCase(cfg config.Configuration, mask *config.SecretMask) UseCase[GetConfigurationRequest, *GetConfigurationResult] {
	return &getConfigurationUseCase{cfg: cfg, mask: mask}
}

func (u *getConfigurationUseCase) Execute(_ context.Context, req GetConfigurationRequest) (*GetConfigurationResult, error) {
	all := u.configurationEntries(u.cfg, u.mask)
	return newPage(all, req.PageRequest, ""), nil
}

// Keeps, of the engines, only the selected one, and names a token without reading it.
// Every value goes through the mask, since a public one may hold a secret (a token in a URL).
func (u *getConfigurationUseCase) configurationEntries(cfg config.Configuration, mask *config.SecretMask) []SettingEntry {
	public := cfg.Public()
	engines, _ := public["engines"].(map[string]any)
	delete(public, "engines")
	if selected, ok := engines[cfg.EngineName]; ok {
		public["engines"] = map[string]any{cfg.EngineName: selected}
	}
	var out []SettingEntry
	u.flatten("", public, mask, &out)
	// Only the web app reads it, so it stays out of Public(), which the templates and the report read.
	if cfg.Web.WorkDirectory != "" {
		out = append(out, newSettingEntry("web.work_directory", mask.Mask(cfg.Web.WorkDirectory), false))
	}
	if cfg.Repository.Token != "" {
		out = append(out, newSettingEntry("repository.token", nil, true))
	}
	if e, ok := cfg.Engine(); ok && e.Token != "" {
		out = append(out, newSettingEntry("engines."+cfg.EngineName+".token", nil, true))
	}
	slices.SortFunc(out, func(a, b SettingEntry) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

func (u *getConfigurationUseCase) flatten(prefix string, m map[string]any, mask *config.SecretMask, out *[]SettingEntry) {
	for k, v := range m {
		key := prefix + k
		if child, ok := v.(map[string]any); ok {
			u.flatten(key+".", child, mask, out)
			continue
		}
		if u.isEmpty(v) {
			continue
		}
		*out = append(*out, newSettingEntry(key, u.maskValue(v, mask), false))
	}
}

func (u *getConfigurationUseCase) maskValue(v any, mask *config.SecretMask) any {
	switch t := v.(type) {
	case string:
		return mask.Mask(t)
	case []string:
		out := make([]string, len(t))
		for i, s := range t {
			out[i] = mask.Mask(s)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = u.maskValue(e, mask)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = u.maskValue(e, mask)
		}
		return out
	default:
		return v
	}
}

func (u *getConfigurationUseCase) isEmpty(v any) bool {
	if v == nil || v == "" {
		return true
	}
	switch r := reflect.ValueOf(v); r.Kind() {
	case reflect.Slice, reflect.Map:
		return r.Len() == 0
	default:
		return false
	}
}
