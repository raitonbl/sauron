package git

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// <dir>/.git/sauron.json: what makes a clone a Git project of Sauron's.
type Marker struct {
	URI         string   `json:"uri"`
	Ref         string   `json:"ref"`
	SubPath     string   `json:"subPath,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	// Written by Add; zero in a marker written before it was recorded.
	AddedAt time.Time `json:"addedAt,omitzero"`
}

// fs.ErrNotExist when the clone has no marker.
func ReadMarker(dir string) (Marker, error) {
	data, err := os.ReadFile(markerPath(dir))
	if err != nil {
		return Marker{}, fmt.Errorf("git: marker: %w", err)
	}
	var m Marker
	if err := json.Unmarshal(data, &m); err != nil {
		return Marker{}, fmt.Errorf("git: marker %s: %w", markerPath(dir), err)
	}
	return m, nil
}

// Replaces the marker atomically: a reader sees the old marker or the new one, never part of one.
func WriteMarker(dir string, m Marker) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("git: marker: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(markerPath(dir)), ".sauron.json.*")
	if err != nil {
		return fmt.Errorf("git: marker: %w", err)
	}
	_, err = f.Write(append(data, '\n'))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), markerPath(dir))
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return fmt.Errorf("git: marker: %w", err)
	}
	return nil
}

func markerPath(dir string) string {
	return filepath.Join(dir, ".git", "sauron.json")
}
