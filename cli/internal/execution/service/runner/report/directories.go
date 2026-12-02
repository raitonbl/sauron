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

// Sets each scenario's Directory, '/' separated: [<project>/]<feature file name>/<scenario name>, fixed in the order
// written before any scenario runs. A folder whose path is another's, letter case aside, gets [2], then [3]: a
// case-insensitive file system would merge them.
func AssignDirectories(planned []model.Scenario) {
	seen := map[string]int{}
	for i := range planned {
		s := planned[i].Pickle
		dir := path.Join(s.Source.Project, FeatureFileBaseName(s.Source.Path), slug(s.Name))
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
