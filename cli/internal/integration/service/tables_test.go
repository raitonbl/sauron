package service

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/sauron/plugin-sdk/step"
)

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) step.Table {
	return step.Table{Header: rows[0], Rows: rows[1:]}
}

func TestReadVariables(t *testing.T) {
	tests := []struct {
		name    string
		table   step.Table
		want    []Variable
		wantErr error
	}{
		{name: "no table", wantErr: step.ErrTable},
		{
			name:  "rows in order",
			table: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", "true"}),
			want:  []Variable{{"TARGET", "staging"}, {"DRY_RUN", "true"}},
		},
		{name: "a name with no value", table: gherkinTable([]string{"name"}, []string{"FLAG"}), want: []Variable{{Name: "FLAG"}}},
		{name: "no name column", table: gherkinTable([]string{"key", "value"}), wantErr: step.ErrTable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			variables := tt.table

			// Act
			got, err := ReadVariables(variables)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		table   step.Table
		want    []string
		wantErr error
	}{
		{name: "rows in order", table: gherkinTable([]string{"artifact"}, []string{"report"}, []string{"sbom"}), want: []string{"report", "sbom"}},
		{name: "no artifact column", table: gherkinTable([]string{"name"}), wantErr: step.ErrTable},
		{name: "no table", wantErr: step.ErrTable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			artifacts := tt.table

			// Act
			got, err := ReadArtifacts(artifacts)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadJobRows(t *testing.T) {
	tests := []struct {
		name    string
		table   step.Table
		want    []JobRow
		wantErr error
	}{
		{
			name:  "every column",
			table: gherkinTable([]string{"name", "runs after", "stage", "start", "status"}, []string{"deploy", "lint, test", "ship", "MANUAL", "WAITING"}),
			want:  []JobRow{{Name: "deploy", RunsAfter: []string{"lint", "test"}, Stage: "ship", Start: StartManual, Status: StatusWaiting}},
		},
		{name: "a name alone", table: gherkinTable([]string{"name"}, []string{"build"}), want: []JobRow{{Name: "build"}}},
		{name: "no table", wantErr: step.ErrTable},
		{name: "an unknown start mode", table: gherkinTable([]string{"name", "start"}, []string{"deploy", "LATER"}), wantErr: ErrUnknownStartMode},
		{name: "an unknown status", table: gherkinTable([]string{"name", "status"}, []string{"deploy", "DONE"}), wantErr: ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			jobs := tt.table

			// Act
			got, err := ReadJobRows(jobs)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadEntries(t *testing.T) {
	size := func(n step.Size) *step.Size { return &n }
	digest := "9F86D081884C7D659A2FEAA0C55AD015A3BF4F1B2B0B822CD15D6C15B0F00A08"
	tests := []struct {
		name    string
		table   step.Table
		want    []Entry
		wantErr string
	}{
		{
			name:  "every column",
			table: gherkinTable([]string{"entry", "size", "sha256"}, []string{"bin/*", "2KiB", digest}),
			want:  []Entry{{Glob: globOf(t, "bin/*"), Size: size(2048), SHA256: strings.ToLower(digest)}},
		},
		{
			name:  "an entry alone, in order",
			table: gherkinTable([]string{"entry"}, []string{"README.md"}, []string{"LICENSE"}),
			want:  []Entry{{Glob: globOf(t, "README.md")}, {Glob: globOf(t, "LICENSE")}},
		},
		{name: "an empty size", table: gherkinTable([]string{"entry", "size"}, []string{"a", ""}), want: []Entry{{Glob: globOf(t, "a")}}},
		{name: "a size of nothing", table: gherkinTable([]string{"entry", "size"}, []string{"a", "0B"}), want: []Entry{{Glob: globOf(t, "a"), Size: size(0)}}},
		{name: "no table", wantErr: "step: invalid table: a table is required"},
		{name: "no entry column", table: gherkinTable([]string{"size"}, []string{"1B"}), wantErr: `step: invalid table: the "entry" column is required`},
		{name: "an unsupported glob", table: gherkinTable([]string{"entry"}, []string{"[ab]"}), wantErr: `step: invalid table: entry [ab]: step: unsupported glob: "[ab]": only * and ? are supported`},
		{name: "a size without a unit", table: gherkinTable([]string{"entry", "size"}, []string{"a", "12"}), wantErr: `step: invalid table: entry a: size: "12" is not a size`},
		{name: "a short sha256", table: gherkinTable([]string{"entry", "sha256"}, []string{"a", "abc"}), wantErr: `step: invalid table: entry a: sha256 "abc": not 64 hex digits`},
		{name: "a sha256 that is not hex", table: gherkinTable([]string{"entry", "sha256"}, []string{"a", strings.Repeat("z", 64)}), wantErr: `step: invalid table: entry a: sha256 "` + strings.Repeat("z", 64) + `": not 64 hex digits`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			entries := tt.table

			// Act
			got, err := ReadEntries(entries)

			// Assert
			if tt.wantErr != "" {
				require.ErrorIs(t, err, step.ErrTable)
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadHeaders(t *testing.T) {
	tests := []struct {
		name    string
		table   step.Table
		want    []Header
		wantErr error
	}{
		{
			name:  "rows in order",
			table: gherkinTable([]string{"header", "value"}, []string{"Accept", "application/zip"}, []string{"X-Trace", "1"}),
			want:  []Header{{"Accept", "application/zip"}, {"X-Trace", "1"}},
		},
		{name: "a header with no value", table: gherkinTable([]string{"header"}, []string{"X-Empty"}), want: []Header{{Name: "X-Empty"}}},
		{name: "no header column", table: gherkinTable([]string{"name", "value"}), wantErr: step.ErrTable},
		{name: "no table", wantErr: step.ErrTable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			headers := tt.table

			// Act
			got, err := ReadHeaders(headers)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadLabels(t *testing.T) {
	tests := []struct {
		name    string
		table   step.Table
		want    []Label
		wantErr error
	}{
		{
			name:  "rows in order",
			table: gherkinTable([]string{"label", "value"}, []string{"org.opencontainers.image.version", "1.4.0"}, []string{"maintainer", "platform"}),
			want:  []Label{{"org.opencontainers.image.version", "1.4.0"}, {"maintainer", "platform"}},
		},
		{name: "a label with no value", table: gherkinTable([]string{"label"}, []string{"stable"}), want: []Label{{Name: "stable"}}},
		{name: "no label column", table: gherkinTable([]string{"name", "value"}), wantErr: step.ErrTable},
		{name: "no table", wantErr: step.ErrTable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			labels := tt.table

			// Act
			got, err := ReadLabels(labels)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

// globOf is s as a step.Glob, which it must be.
func globOf(t *testing.T, s string) step.Glob {
	t.Helper()
	g, err := step.ParseGlob(s)
	require.NoError(t, err)
	return g
}
