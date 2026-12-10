package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	execmodel "github.com/raitonbl/sauron/cli/internal/execution/model"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
	pkgfs "github.com/raitonbl/sauron/cli/pkg/fs"
)

const (
	maxFileBytes = 1 << 20
	DefaultRef   = "main"
	maxURILength = 2048
	maxRefLength = 255
)

// markerFile is slash separated, as the root takes it on every platform.
const markerFile = ".git/sauron.json"

// A project holds at most one of each pair.
var (
	indexFiles  = []string{"index.yaml", "index.json"}
	valuesFiles = []string{"values.yaml", "values.json"}
)

// How the index and the values file are decoded: app/config's, or a test's.
type decoder struct {
	index  func(name string, data []byte, types map[string]config.Type) (config.Index, error)
	values func(name string, data []byte) (map[string]string, error)
	preset func(name string, data []byte) (map[string]string, error)
}

var configDecoder = decoder{index: config.ReadIndex, values: config.ReadValues, preset: config.ReadPreset}

// A preset's file is <name> and one of these, directly in the project.
var presetSuffixes = []string{".preset.yaml", ".preset.json"}

// Fills p from root's index and values files. Every problem of a file goes to p.Problems under its name and none
// fails the read, as validation reports them. The index sets Description and Tags: a Git project's marker overrides.
func (d decoder) describe(root *os.Root, types map[string]config.Type, p *execmodel.Project) {
	problems := map[string]error{}
	var err error
	p.IndexFile, err = findOne(root, indexFiles)
	if err != nil {
		problems[p.IndexFile] = err
	} else if p.IndexFile != "" {
		index, err := decode(root, p.IndexFile, func(name string, data []byte) (config.Index, error) {
			return d.index(name, data, types)
		})
		if err != nil {
			problems[p.IndexFile] = err
		}
		p.Description, p.Tags, p.Parameters, p.Types = index.Description, index.Tags, index.Parameters, index.Types
	}
	p.ValuesFile, err = findOne(root, valuesFiles)
	if err != nil {
		problems[p.ValuesFile] = err
	} else if p.ValuesFile != "" {
		p.Values, err = decode(root, p.ValuesFile, d.values)
		if err != nil {
			problems[p.ValuesFile] = err
		}
	}
	d.describePresets(root, p, problems)
	if len(problems) > 0 {
		p.Problems = problems
	}
}

// A file that cannot be listed or is not a regular file is no preset, as a project goes.
func (d decoder) describePresets(root *os.Root, p *execmodel.Project, problems map[string]error) {
	entries, _ := fs.ReadDir(root.FS(), ".")
	files := map[string][]string{}
	for _, e := range entries {
		if name, ok := presetName(e.Name()); ok && e.Type().IsRegular() {
			files[name] = append(files[name], e.Name())
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		found := files[name]
		if len(found) > 1 {
			problems[found[0]] = fmt.Errorf("%s and %s both exist: keep one", found[0], found[1])
			continue
		}
		if !execservice.ValidPresetName(name) {
			problems[found[0]] = errors.New(execservice.PresetNameRule)
			continue
		}
		values, err := decode(root, found[0], d.preset)
		if err != nil {
			problems[found[0]] = err
			continue
		}
		if p.Presets == nil {
			p.Presets = map[string]execmodel.Preset{}
		}
		p.Presets[name] = execmodel.Preset{File: found[0], Values: values}
	}
}

func decode[T any](root *os.Root, file string, f func(name string, data []byte) (T, error)) (T, error) {
	data, err := readFile(root, file)
	if err != nil {
		var zero T
		return zero, err
	}
	return f(file, data)
}

// The one of names root holds, "" when none; with two, the first and an error.
func findOne(root *os.Root, names []string) (string, error) {
	var found []string
	for _, name := range names {
		if _, err := root.Lstat(name); err == nil {
			found = append(found, name)
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return found[0], fmt.Errorf("%s and %s both exist: keep one", found[0], found[1])
}

// Opened non-blocking, as a FIFO would wait for a writer, and through root, so that no link leads out of it. A file
// that is not a regular one does not exist as far as a project goes.
func readFile(root *os.Root, name string) ([]byte, error) {
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("project: %s: %w", name, fs.ErrNotExist)
	case err != nil:
		return nil, fmt.Errorf("%w: %s: %w", ErrFileUnreadable, name, err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("project: stat %s: %w", name, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("project: %s is not a regular file: %w", name, fs.ErrNotExist)
	}
	// Measured again as read: the file may grow after Stat.
	data, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, fmt.Errorf("project: read %s: %w", name, err)
	}
	if len(data) > maxFileBytes {
		return nil, fmt.Errorf("%w: %s", ErrFileTooLarge, name)
	}
	return data, nil
}

// A file a run reads, by its '/' separated path in the project: a .feature file directly in it or in a folder one
// level down that is not hidden, or the index, the values file or a preset file directly in it.
func IsProjectFile(name string) bool {
	if dir, file, ok := strings.Cut(name, "/"); ok {
		return pkgfs.IsName(dir) && !isHidden(dir) && pkgfs.IsName(file) && filepath.Ext(file) == execmodel.FeatureExtension
	}
	_, preset := presetName(name)
	return pkgfs.IsName(name) && (filepath.Ext(name) == execmodel.FeatureExtension || slices.Contains(indexFiles, name) || slices.Contains(valuesFiles, name) || preset)
}

// The preset file's name, whether or not it is a valid one.
func presetName(file string) (string, bool) {
	for _, suffix := range presetSuffixes {
		if name, ok := strings.CutSuffix(file, suffix); ok && name != "" {
			return name, true
		}
	}
	return "", false
}

// Looks at the authority without url.Parse: git hands a URI that fails to parse to curl, which still sends the credentials.
func HasUserinfo(uri string) bool {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok || !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") {
		return false
	}
	authority, _, _ := strings.Cut(rest, "/")
	authority, _, _ = strings.Cut(authority, "?")
	authority, _, _ = strings.Cut(authority, "#")
	return strings.Contains(authority, "@")
}

// The rules every adapter applies to a Git project's arguments. Each returns reasons only, none for "": whether a
// value is required is the caller's to say. A URI or a ref reaches git after "--", and one starting with - is refused
// besides, so neither reads as an option.
func URIProblems(uri string) []string {
	reasons := argumentProblems(uri, maxURILength)
	// No token may reach the marker, the API or a report.
	if HasUserinfo(uri) {
		reasons = append(reasons, "credentials go in git's credential helper, not in the URI")
	}
	return reasons
}

func RefProblems(ref string) []string {
	return argumentProblems(ref, maxRefLength)
}

func SubPathProblems(subPath string) []string {
	if subPath == "" {
		return nil
	}
	if !utf8.ValidString(subPath) || strings.Contains(subPath, `\`) || slices.ContainsFunc(strings.Split(subPath, "/"), func(s string) bool { return s == "" || s == "." || s == ".." }) {
		return []string{"a relative path inside the repository, / separated, with no . or .. segment"}
	}
	return nil
}

func argumentProblems(value string, maxLength int) []string {
	var reasons []string
	if utf8.RuneCountInString(value) > maxLength {
		reasons = append(reasons, fmt.Sprintf("more than %d characters", maxLength))
	}
	if strings.ContainsFunc(value, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		reasons = append(reasons, "holds whitespace or a control character")
	}
	if strings.HasPrefix(value, "-") {
		reasons = append(reasons, "must not start with -")
	}
	return reasons
}

// The marker of a clone Sauron added; nil for a local project, whose folder holds no marker.
func readMarker(dir *os.Root) (*git.Marker, error) {
	data, err := readFile(dir, markerFile)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m git.Marker
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("project: %s: %w", markerFile, err)
	}
	return &m, nil
}

// The *.feature files directly in root and in its folders one level down, hidden, linked and unreadable ones aside,
// which is what a run finds.
func countFeatures(root *os.Root) (int, error) {
	return countFeaturesIn(root, ".")
}

// dir is "." for the root, whose folders are read too. A folder that cannot be read is skipped.
func countFeaturesIn(root *os.Root, dir string) (int, error) {
	entries, err := fs.ReadDir(root.FS(), dir)
	switch {
	case err != nil && dir != ".":
		return 0, nil
	case err != nil:
		return 0, fmt.Errorf("project: list features: %w", err)
	}
	n := 0
	for _, e := range entries {
		switch {
		case e.IsDir() && dir == "." && !isHidden(e.Name()):
			m, _ := countFeaturesIn(root, e.Name())
			n += m
		case !e.IsDir() && filepath.Ext(e.Name()) == execmodel.FeatureExtension:
			n++
		}
	}
	return n, nil
}

// Folders starting with a dot are Sauron's own (.git, the clone being added), never projects.
// The '/' separated folder that holds p, "" for the root's.
func folderOf(p string) string {
	if dir := path.Dir(p); dir != "." {
		return dir
	}
	return ""
}

// The one of names found holds that comes first in names, "" when none.
func firstOf(names, found []string) string {
	for _, name := range names {
		if slices.Contains(found, name) {
			return name
		}
	}
	return ""
}

func isHidden(name string) bool { return strings.HasPrefix(name, ".") }
