package git

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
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
	// The shared values set in the web app, as text, by parameter name: over the repository's values file.
	Values map[string]string `json:"values,omitempty"`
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
	if err := pkgfs.WriteFileAtomic(markerPath(dir), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("git: marker: %w", err)
	}
	return nil
}

func markerPath(dir string) string {
	return filepath.Join(dir, ".git", "sauron.json")
}
