package git

import "context"

// <dir>/.git/sauron.json: what makes a clone a Git project of Sauron's.
type Marker struct {
	URI         string   `json:"uri"`
	Ref         string   `json:"ref"`
	SubPath     string   `json:"subPath,omitempty"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

// fs.ErrNotExist when the clone has no marker.
func ReadMarker(dir string) (Marker, error) {
	return Marker{}, errNotImplemented
}

// Replaces the marker atomically.
func WriteMarker(dir string, m Marker) error {
	return errNotImplemented
}

// Blocks until it holds the clone's lock, flock(2) on <dir>/.git/sauron.lock: around Fetch with Reset or
// AddWorktree, Add's marker write, RemoveWorktree and Remove. Off unix it locks nothing.
func Lock(ctx context.Context, dir string) (unlock func() error, err error) {
	return nil, errNotImplemented
}
