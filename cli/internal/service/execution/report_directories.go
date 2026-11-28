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

// scenarioDirectories is each scenario's folder in the report, [<collection>/]<feature file
// name>/<scenario name>, fixed in the order written before any scenario runs. A folder whose
// path is another's, letter case aside, such as another row of an outline whose name has no
// placeholder, gets [2], then [3] and so on: a case-insensitive file system would merge them.
type scenarioDirectories struct {
	root string
	// rel is each scenario's folder, relative to root, by its Location.
	rel map[string]string
}

func newScenarioDirectories(root string, planned []service.PlannedScenario) scenarioDirectories {
	seen := map[string]int{}
	rel := map[string]string{}
	for _, p := range planned {
		s := p.Scenario
		dir := filepath.Join(s.Source.Collection, featureName(s.Source.Path), slug(s.Name))
		folded := strings.ToLower(dir)
		seen[folded]++
		if n := seen[folded]; n > 1 {
			dir += "[" + strconv.Itoa(n) + "]"
		}
		rel[s.Location()] = dir
	}
	return scenarioDirectories{root: root, rel: rel}
}

func (d scenarioDirectories) of(s service.Scenario) string {
	return filepath.Join(d.root, d.rel[s.Location()])
}

// relativeOf is s's folder relative to the root, '/' separated, as the run's overview lists it.
func (d scenarioDirectories) relativeOf(s service.Scenario) string {
	return filepath.ToSlash(d.rel[s.Location()])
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
