package runtime

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

func TestTemplateData(t *testing.T) {
	at := time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC)
	full := RunContext{
		Parameters:    map[string]string{"version": "1.2.3"},
		Configuration: map[string]any{"execution": map[string]any{"scenario_timeout": "30m0s"}},
		Repository:    Repository{Kind: "gitlab", URL: "https://gitlab.local"},
		Engine:        Engine{Name: "argo-prod", Kind: "argo-workflows", URL: "https://argo.local", Namespace: "ci"},
		Date:          time.Date(2026, 3, 8, 23, 30, 0, 0, time.FixedZone("UTC-2", -2*60*60)),
		HTTPServers:   map[string]string{"nexus": "https://nexus.local/repository"},
	}
	zeroDate := map[string]any{"Day": "01", "Instant": "-62135596800000", "Month": "01", "Year": "0001"}
	noServers := map[string]any{"Servers": map[string]any{}}
	tests := []struct {
		name   string
		rc     RunContext
		writes func(*State)
		want   map[string]any
	}{
		{
			name:   "before any action",
			rc:     RunContext{Engine: Engine{Name: "gitlab-ci", Kind: "gitlab"}},
			writes: func(*State) {},
			want: map[string]any{
				"Parameters":    map[string]any{},
				"Configuration": map[string]any{},
				"Config":        map[string]any{},
				"Repository":    map[string]any{"Kind": "", "URL": ""},
				"Engine":        map[string]any{"Name": "gitlab-ci", "Kind": "gitlab", "URL": ""},
				"Execution":     map[string]any{"Values": map[string]any{}},
				"Values":        map[string]any{},
				"Date":          zeroDate,
				"HTTP":          noServers,
			},
		},
		{
			name: "every namespace",
			rc:   full,
			writes: func(s *State) {
				_ = s.SetGitRef(step.GitRef{
					Branch: "release/1", SHA: "0123456789abcdef", Event: step.EventMergeRequest, At: at,
					MergeRequest: step.MergeRequest{ID: 4, URL: "https://gitlab.local/mr/4"},
				})
				_ = s.SetWorkflow(step.Workflow{ID: "42", URL: "https://gitlab.local/p/42", IID: 7})
				_ = s.Set("limit", 5*time.Minute)
				_ = s.Set("tags", []string{"a", "b"})
				s.SetDir("/tmp/s")
				_ = s.SetFile("report", "report.json")
			},
			want: map[string]any{
				"Parameters":    map[string]any{"version": "1.2.3"},
				"Configuration": full.Configuration,
				"Config":        full.Configuration,
				"Repository":    map[string]any{"Kind": "gitlab", "URL": "https://gitlab.local"},
				"Engine":        map[string]any{"Name": "argo-prod", "Kind": "argo-workflows", "URL": "https://argo.local", "Namespace": "ci"},
				"Git": map[string]any{
					"Branch": "release/1",
					"Commit": map[string]any{"SHA": "0123456789abcdef", "ShortSHA": "01234567"},
					"Event":  "merge_request",
					"At":     "2026-11-22T10:00:00Z",
				},
				"MergeRequest": map[string]any{"ID": int64(4), "URL": "https://gitlab.local/mr/4"},
				"Workflow":     map[string]any{"ID": "42", "URL": "https://gitlab.local/p/42", "IID": int64(7)},
				"Files":        map[string]any{"report": "/tmp/s/report.json"},
				"Execution":    map[string]any{"Values": map[string]any{"limit": "5m0s", "tags": "a, b"}},
				"Values":       map[string]any{"limit": "5m0s", "tags": "a, b"},
				"Date":         map[string]any{"Day": "09", "Instant": "1773019800000", "Month": "03", "Year": "2026"},
				"HTTP":         map[string]any{"Servers": map[string]any{"nexus": map[string]any{"URL": "https://nexus.local/repository"}}},
			},
		},
		{
			name: "a branch the context named, before a commit",
			rc:   RunContext{},
			writes: func(s *State) {
				_ = s.SetGitRef(step.GitRef{Branch: "main"})
			},
			want: map[string]any{
				"Parameters":    map[string]any{},
				"Configuration": map[string]any{},
				"Config":        map[string]any{},
				"Repository":    map[string]any{"Kind": "", "URL": ""},
				"Engine":        map[string]any{"Name": "", "Kind": "", "URL": ""},
				"Git":           map[string]any{"Branch": "main"},
				"Execution":     map[string]any{"Values": map[string]any{}},
				"Values":        map[string]any{},
				"Date":          zeroDate,
				"HTTP":          noServers,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := NewState()
			s.Open()
			tt.writes(s)
			s.Seal()

			// Act
			got, err := templateData(s, tt.rc)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDynamicValueFields(t *testing.T) {
	// Act
	got := DynamicValueFields()

	// Assert
	var paths []string
	for _, v := range got {
		paths = append(paths, v.Path)
		assert.NotEmpty(t, v.Description, v.Path)
	}
	assert.IsIncreasing(t, paths)
	for _, want := range []string{
		".Parameters.<name>", ".Values.<key>", ".Execution.Values.<key>",
		".Git.Branch", ".Git.Commit.SHA", ".Git.Commit.ShortSHA", ".Git.Event", ".Git.At",
		".MergeRequest.ID", ".MergeRequest.URL", ".Workflow.ID", ".Workflow.URL", ".Workflow.IID", ".Files.<name>",
		".Date.Day", ".Date.Instant", ".Date.Month", ".Date.Year", ".HTTP.Servers.<name>.URL",
		".Repository.Kind", ".Engine.Namespace", ".Configuration.repository.url", ".Config.engines.<name>.kind",
	} {
		assert.Contains(t, paths, want)
	}
}

func TestDynamicValueFieldDescriptionsAreUsed(t *testing.T) {
	// Arrange
	paths := map[string]bool{}
	for _, v := range DynamicValueFields() {
		paths[v.Path] = true
	}

	// Act
	var stale []string
	for path := range dynamicValueFieldDescriptions {
		if !paths[path] {
			stale = append(stale, path)
		}
	}

	// Assert
	assert.Empty(t, stale)
}

func TestFormatValueConvertsBack(t *testing.T) {
	tests := []struct {
		placeholder string
		value       any
		want        string
	}{
		{placeholder: "string", value: "x", want: "x"},
		{placeholder: "int", value: int64(-4), want: "-4"},
		{placeholder: "float", value: 1.5, want: "1.5"},
		{placeholder: "bool", value: true, want: "true"},
		{placeholder: "duration", value: 90 * time.Second, want: "1m30s"},
		{placeholder: "timestamp", value: time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC), want: "2026-11-22T10:00:00Z"},
		{placeholder: "date", value: step.Date{Year: 2026, Month: time.November, Day: 22}, want: "2026-11-22"},
		{placeholder: "size", value: step.Size(1500), want: "1500B"},
		{placeholder: "[]int", value: []int64{80, 443}, want: "80, 443"},
	}
	for _, tt := range tests {
		t.Run(tt.placeholder, func(t *testing.T) {
			// Arrange
			d := single(t, "{"+tt.placeholder+"}")

			// Act
			got, err := formatValue(tt.value)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			back, err := d.value(0, got, nil)
			require.NoError(t, err)
			assert.Equal(t, tt.value, back)
		})
	}
}

func TestFormatValueRefuses(t *testing.T) {
	_, err := formatValue(step.Table{})
	assert.ErrorContains(t, err, "is not a placeholder's value")
}
