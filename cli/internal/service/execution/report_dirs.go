package execution

import (
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/delfimarime/sauron/cli/internal/service"
)

// maxNameBytes bounds a scenario's folder name, its [n] aside, well under a file system's 255.
const maxNameBytes = 100

// scenarioDirectories is each scenario's folder in the report, [<book>/]<feature file
// name>/<scenario name>, fixed in the order written before any scenario runs. A folder whose
// path is another's, letter case aside, such as another row of an outline whose name has no
// placeholder, gets [2], then [3] and so on: a case-insensitive file system would merge them.
type scenarioDirectories struct {
	root string
	// rel is each scenario's folder, relative to root.
	rel map[scenarioKey]string
}

// scenarioKey finds a scenario by its file and line: godog parses the files again, so its
// pickle ids are not the plan's.
type scenarioKey struct {
	path string
	line int64
}

func keyOf(s service.Scenario) scenarioKey {
	return scenarioKey{path: s.Source.Path, line: s.Line()}
}

func newScenarioDirectories(root string, features []service.Feature) scenarioDirectories {
	seen := map[string]int{}
	rel := map[scenarioKey]string{}
	for _, f := range features {
		for _, p := range f.Pickles {
			s := service.Scenario{Source: f.Source, Pickle: p}
			dir := filepath.Join(f.Source.Book, featureName(f.Source.Path), slug(s.Name))
			folded := strings.ToLower(dir)
			seen[folded]++
			if n := seen[folded]; n > 1 {
				dir += "[" + strconv.Itoa(n) + "]"
			}
			rel[keyOf(s)] = dir
		}
	}
	return scenarioDirectories{root: root, rel: rel}
}

func (d scenarioDirectories) of(s service.Scenario) string {
	return filepath.Join(d.root, d.rel[keyOf(s)])
}

// relativeOf is s's folder relative to the root, '/' separated, as the run's overview lists it.
func (d scenarioDirectories) relativeOf(s service.Scenario) string {
	return filepath.ToSlash(d.rel[keyOf(s)])
}

// slug keeps letters, digits, '-', '_' and '.' and turns every other run of characters into
// one '-', so a scenario name is a safe file name, cut to maxNameBytes on a character.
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
