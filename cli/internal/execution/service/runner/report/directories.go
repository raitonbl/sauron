package report

import (
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

// The [n] suffix is not counted; a file system allows 255.
const maxNameBytes = 100

// Sets each scenario's Directory, '/' separated: [<project>/]<feature file name>/<scenario name> for a file at the
// project's root, [<project>/]<folder>/<feature file name>.feature/<scenario name> for one in a folder, fixed in the
// order written before any scenario runs. The kept extension keeps a folder file's scenarios out of a root file's
// scenario folders: sub.feature's are in sub/<scenario name>. A root scenario whose folder would be a folder file's
// own, such as sub.feature's scenario "a.feature" beside sub/a.feature, is numbered so neither holds the other. A
// folder whose path is another's, letter case aside, gets [2], then [3]: a case-insensitive file system would merge
// them.
func AssignDirectories(planned []model.Scenario) {
	seen := map[string]int{}
	for _, p := range planned {
		if p.Pickle.Source.Dir != "" {
			seen[strings.ToLower(path.Join(p.Pickle.Source.Project, p.Pickle.Source.Name()))] = 1
		}
	}
	for i := range planned {
		s := planned[i].Pickle
		file := FeatureFileBaseName(s.Source.Path)
		if s.Source.Dir != "" {
			file = s.Source.Name()
		}
		dir := path.Join(s.Source.Project, file, slug(s.Name))
		folded := strings.ToLower(dir)
		seen[folded]++
		if n := seen[folded]; n > 1 {
			dir += "[" + strconv.Itoa(n) + "]"
		}
		planned[i].Directory = dir
	}
}

func FeatureFileBaseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// Keeps letters, digits, '-', '_' and '.', turns every other run into one '-' and cuts to maxNameBytes on a character.
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := b.String()
	if len(s) > maxNameBytes {
		s = strings.ToValidUTF8(s[:maxNameBytes], "")
	}
	s = strings.Trim(s, "-.")
	if s == "" {
		return "scenario"
	}
	return s
}
