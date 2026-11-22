package wire

import (
	"errors"
	"fmt"
	"maps"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// errNoFiles is a change to a nil *Files: one Sauron did not send.
var errNoFiles = errors.New("wire: no files: the request did not come from Sauron")

// Files are the files an operation receives: the scenario's, as they stood when the step
// called it. It records every SetFile and UnsetFile, in order, and they reach Sauron
// ahead of the FileChanges of the operation's response. A nil *Files has no file and
// refuses changes.
type Files struct {
	dir   string
	files map[string]string
	made  []FileChange
}

// NewFiles returns the Files of the scenario's folder dir, holding a copy of files.
func NewFiles(dir string, files map[string]string) *Files {
	f := &Files{dir: dir, files: maps.Clone(files)}
	if f.files == nil {
		f.files = map[string]string{}
	}
	return f
}

func (f *Files) GetFile(name string) (string, error) {
	var path string
	ok := false
	if f != nil {
		path, ok = f.files[name]
	}
	if !ok {
		return "", fmt.Errorf("%w: %q", step.ErrNoFile, name)
	}
	return path, nil
}

func (f *Files) SetFile(name, path string) error {
	if f == nil {
		return errNoFiles
	}
	path, err := step.ResolveFile(f.dir, name, path)
	if err != nil {
		return err
	}
	f.files[name] = path
	f.made = append(f.made, FileChange{Name: name, Path: path, Action: ActionSet})
	return nil
}

func (f *Files) UnsetFile(name string) error {
	if f == nil {
		return errNoFiles
	}
	delete(f.files, name)
	f.made = append(f.made, FileChange{Name: name, Action: ActionUnset})
	return nil
}

func (f *Files) Dir() string {
	if f == nil {
		return ""
	}
	return f.dir
}

func (f *Files) Files() map[string]string {
	if f == nil {
		return map[string]string{}
	}
	return maps.Clone(f.files)
}

// changes are the SetFiles and UnsetFiles made so far, in order.
func (f *Files) changes() []FileChange {
	if f == nil {
		return nil
	}
	return f.made
}
