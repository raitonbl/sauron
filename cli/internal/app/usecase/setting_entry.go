package usecase

import (
	"encoding/json"
	"fmt"
)

// A sensitive SettingEntry never has a value.
type SettingEntry struct {
	Key       string `json:"key"`
	Value     any    `json:"value,omitempty"`
	Sensitive bool   `json:"sensitive,omitzero"`
}

func NewSettingEntry(key string, value any, sensitive bool) SettingEntry {
	if sensitive {
		return SettingEntry{Key: key, Sensitive: true}
	}
	return SettingEntry{Key: key, Value: value}
}

// Writes no value for a sensitive entry, even one built without NewSettingEntry.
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
