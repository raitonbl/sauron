package runtime

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/raitonbl/sauron/plugin-sdk/step"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type DynamicValueField struct {
	// Such as .Git.Branch; a segment in angle brackets, such as <name>, stands for any key of its map.
	Path        string
	Description string
}

var dynamicValueFieldDescriptions = map[string]string{
	".Parameters.<name>":                                      "A test parameter of the run, given on the command line or in the environment, as text.",
	".Configuration.repository.kind":                          "The repository's kind: gitlab or github.",
	".Configuration.repository.url":                           "The repository's address.",
	".Configuration.engines.<name>.kind":                      "The engine's kind, such as argo-workflows; empty for the repository's own CI.",
	".Configuration.engines.<name>.url":                       "The engine's address, for an engine of its own.",
	".Configuration.engines.<name>.namespace":                 "The namespace of an argo-workflows engine's workflow templates.",
	".Configuration.engines.<name>.refParameter":              "The argo-workflows template parameter that receives the Git ref.",
	".Configuration.engines.<name>.$ref":                      "repository when the engine is the repository's own CI, else empty.",
	".Configuration.execution.scenario_timeout":               "How long each scenario may take, as a duration.",
	".Configuration.execution.post_execution_cleanup.enabled": "Whether merge requests a scenario opened are closed after it.",
	".Configuration.execution.commands.environment":           "The host's variables a local run is given, beside PATH, HOME, TMPDIR, LANG and LC_ALL.",
	".Configuration.execution.commands.max_output":            "The bytes each output stream of a run may hold.",
	".Configuration.registries.maven.server":                  "The http.servers entry that is the Maven registry; empty for Maven Central.",
	".Configuration.registries.maven.pull_wait":               "How long a Maven package the registry does not have yet is waited for, as a duration.",
	".Configuration.registries.npm.server":                    "The http.servers entry that is the npm registry; empty for the one ~/.npmrc names, else registry.npmjs.org.",
	".Configuration.registries.npm.pull_wait":                 "How long an npm package the registry does not have yet is waited for, as a duration.",
	".Configuration.registries.npm.client":                    "Whose configuration files the npm registry and its credentials are read from: auto, npm, pnpm or yarn.",
	".Configuration.registries.container.provider":            "The CLI containers run with: docker or podman.",
	".Configuration.registries.container.pull_wait":           "How long an image the registry does not have yet is waited for, as a duration.",
	".Configuration.registries.container.platform":            "The os/arch an image's labels are read for.",
	".Repository.Kind":                                        "The repository's kind: gitlab or github.",
	".Repository.URL":                                         "The repository's address.",
	".Engine.Name":                                            "The name of the engine the scenarios run on, as the configuration declares it.",
	".Engine.Kind":                                            "The engine's kind; the repository's kind for its own CI.",
	".Engine.URL":                                             "The engine's address; the repository's for its own CI.",
	".Engine.Namespace":                                       "The namespace of an Argo Workflows engine; absent for any other.",
	".Git.Branch":                                             "The branch the scenario works on, once a step names or creates it.",
	".Git.Commit.SHA":                                         "The commit the scenario made, once it has pushed one.",
	".Git.Commit.ShortSHA":                                    "The first 8 characters of .Git.Commit.SHA, as Git hosts show it.",
	".Git.Event":                                              "The last Git event the scenario caused: push or merge_request.",
	".Git.At":                                                 "When .Git.Event happened, by the host's clock, in RFC 3339.",
	".MergeRequest.ID":                                        "The merge request the scenario works on or opened.",
	".MergeRequest.URL":                                       "The address of that merge request.",
	".Workflow.ID":                                            "The workflow run the last action started or caused.",
	".Workflow.URL":                                           "The address of that workflow run.",
	".Workflow.IID":                                           "The number of that workflow run within its project (GitLab) or its workflow (GitHub); absent on Argo Workflows.",
	".Date.Day":                                               "The day the execution was created, in UTC, as two digits.",
	".Date.Instant":                                           "The moment the execution was created, as milliseconds since the Unix epoch, such as 1797084245123.",
	".Date.Month":                                             "The month the execution was created, in UTC, as two digits.",
	".Date.Year":                                              "The year the execution was created, in UTC, as four digits.",
	".HTTP.Servers.<name>.URL":                                "The URL of an http.servers entry; its security is never reachable.",
	".Execution.Values.<key>":                                 "A value the scenario's steps and plugins share, written out in the notation.",
	".Files.<name>":                                           "The absolute path of a file the scenario's steps and plugins share, once one sets it.",
}

var namespaceAliases = map[string]string{".Config.": ".Configuration.", ".Values.": ".Execution.Values."}

// Read from the data as a scenario has it once every namespace is produced, so no field
// is missed.
func DynamicValueFields() []DynamicValueField {
	rc := RunContext{
		Parameters:    map[string]string{"<name>": ""},
		Configuration: config.Configuration{Engines: map[string]config.Engine{"<name>": {}}}.PublicWithEmpty(),
		Engine:        Engine{Namespace: "-"},
		HTTPServers:   map[string]string{"<name>": ""},
	}
	d, err := templateData(completeSource{}, rc)
	if err != nil {
		panic(err) // completeSource's values are all text
	}
	var out []DynamicValueField
	walkLeafPaths("", d, func(path string) {
		key := path
		for alias, of := range namespaceAliases {
			if rest, ok := strings.CutPrefix(path, alias); ok {
				key = of + rest
			}
		}
		out = append(out, DynamicValueField{Path: path, Description: dynamicValueFieldDescriptions[key]})
	})
	slices.SortFunc(out, func(a, b DynamicValueField) int { return strings.Compare(a.Path, b.Path) })
	return out
}

type completeSource struct{}

func (completeSource) Snapshot() map[string]any { return map[string]any{"<key>": ""} }

func (completeSource) GitRef() (step.GitRef, bool) {
	return step.GitRef{
		Branch: "-", SHA: "-", Event: step.EventPush, At: time.Unix(0, 0),
		MergeRequest: step.MergeRequest{ID: 1, URL: "-"},
	}, true
}

func (completeSource) Workflow() (step.Workflow, bool) {
	return step.Workflow{ID: "-", URL: "-", IID: 1}, true
}

func (completeSource) Files() map[string]string { return map[string]string{"<name>": "-"} }

// A namespace no action has produced yet, and a field it does not have yet, are left out, so a
// template that uses them fails naming them.
func templateData(s DynamicValueSource, rc RunContext) (map[string]any, error) {
	values, err := formattedValues(s)
	if err != nil {
		return nil, err
	}
	engine := map[string]any{"Name": rc.Engine.Name, "Kind": rc.Engine.Kind, "URL": rc.Engine.URL}
	if rc.Engine.Namespace != "" {
		engine["Namespace"] = rc.Engine.Namespace
	}
	parameters := make(map[string]any, len(rc.Parameters))
	for k, v := range rc.Parameters {
		parameters[k] = v
	}
	configuration := rc.Configuration
	if configuration == nil {
		configuration = map[string]any{}
	}
	servers := make(map[string]any, len(rc.HTTPServers))
	for name, url := range rc.HTTPServers {
		servers[name] = map[string]any{"URL": url}
	}
	date := rc.Date.UTC()
	out := map[string]any{
		"Parameters":    parameters,
		"Configuration": configuration,
		"Config":        configuration,
		"Repository":    map[string]any{"Kind": rc.Repository.Kind, "URL": rc.Repository.URL},
		"Engine":        engine,
		"Execution":     map[string]any{"Values": values},
		"Values":        values,
		"Date":          map[string]any{"Day": date.Format("02"), "Instant": strconv.FormatInt(date.UnixMilli(), 10), "Month": date.Format("01"), "Year": date.Format("2006")},
		"HTTP":          map[string]any{"Servers": servers},
	}
	if ref, ok := s.GitRef(); ok {
		out["Git"] = gitData(ref)
		if mr := ref.MergeRequest; mr.ID != 0 {
			out["MergeRequest"] = map[string]any{"ID": mr.ID, "URL": mr.URL}
		}
	}
	if w, ok := s.Workflow(); ok {
		workflow := map[string]any{"ID": w.ID, "URL": w.URL}
		if w.IID != 0 {
			workflow["IID"] = w.IID
		}
		out["Workflow"] = workflow
	}
	if files := s.Files(); len(files) > 0 {
		paths := make(map[string]any, len(files))
		for name, path := range files {
			paths[name] = path
		}
		out["Files"] = paths
	}
	return out, nil
}

func gitData(ref step.GitRef) map[string]any {
	git := map[string]any{"Branch": ref.Branch}
	if ref.SHA != "" {
		git["Commit"] = map[string]any{"SHA": ref.SHA, "ShortSHA": shortSHA(ref.SHA)}
	}
	if ref.Event != "" {
		git["Event"] = string(ref.Event)
	}
	if !ref.At.IsZero() {
		git["At"] = ref.At.Format(time.RFC3339Nano)
	}
	return git
}

func formattedValues(s DynamicValueSource) (map[string]any, error) {
	snapshot := s.Snapshot()
	out := make(map[string]any, len(snapshot))
	for k, v := range snapshot {
		text, err := formatValue(v)
		if err != nil {
			return nil, fmt.Errorf("runtime: value %q: %w", k, err)
		}
		out[k] = text
	}
	return out, nil
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}

func walkLeafPaths(prefix string, v any, leaf func(path string)) {
	m, ok := v.(map[string]any)
	if !ok {
		leaf(prefix)
		return
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		walkLeafPaths(prefix+"."+k, m[k], leaf)
	}
}

// The result converts back to the same value where a parameter of its type expects it.
func formatValue(v any) (string, error) {
	v, err := step.Value(v)
	if err != nil {
		return "", err
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case bool:
		return strconv.FormatBool(x), nil
	case time.Duration:
		return x.String(), nil
	case time.Time:
		return x.Format(time.RFC3339Nano), nil
	case step.Date:
		return x.String(), nil
	case step.Size:
		return strconv.FormatInt(int64(x), 10) + "B", nil
	}
	rv := reflect.ValueOf(v)
	items := make([]string, rv.Len())
	for i := range items {
		if items[i], err = formatValue(rv.Index(i).Interface()); err != nil {
			return "", err
		}
	}
	return strings.Join(items, ", "), nil
}
