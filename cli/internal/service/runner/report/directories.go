package report

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// The [n] suffix is not counted; a file system allows 255.
const maxNameBytes = 100

// [<collection>/]<feature file name>/<scenario name>, fixed in the order written before any scenario runs. A folder whose
// path is another's, letter case aside, gets [2], then [3]: a case-insensitive file system would merge them.
type ScenarioDirectories struct {
	root               string
	relativeByLocation map[string]string
}

func NewScenarioDirectories(root string, planned []service.Scenario) ScenarioDirectories {
	seen := map[string]int{}
	rel := map[string]string{}
	for _, p := range planned {
		s := p.Pickle
		dir := filepath.Join(s.Source.Collection, FeatureFileBaseName(s.Source.Path), slug(s.Name))
		folded := strings.ToLower(dir)
		seen[folded]++
		if n := seen[folded]; n > 1 {
			dir += "[" + strconv.Itoa(n) + "]"
		}
		rel[s.Location()] = dir
	}
	return ScenarioDirectories{root: root, relativeByLocation: rel}
}

func (d ScenarioDirectories) Of(s service.SourcedPickle) string {
	return filepath.Join(d.root, d.relativeByLocation[s.Location()])
}

// '/' separated, as the run's overview lists it.
func (d ScenarioDirectories) RelativeOf(s service.SourcedPickle) string {
	return filepath.ToSlash(d.relativeByLocation[s.Location()])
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
		cut := maxNameBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut]
	}
	s = strings.Trim(s, "-.")
	if s == "" {
		return "scenario"
	}
	return s
}
