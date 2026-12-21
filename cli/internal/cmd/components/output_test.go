package components

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseFormat(t *testing.T) {
	tests := []struct {
		in      string
		want    Format
		wantMsg string
	}{
		{in: "table", want: FormatTable},
		{in: "wide", want: FormatWide},
		{in: "name", want: FormatName},
		{in: "json", want: FormatJSON},
		{in: "yaml", want: FormatYAML},
		{in: "xml", wantMsg: `-o "xml": the formats are table, wide, name, json, yaml`},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Act
			got, err := ParseFormat(tt.in)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTableWrite(t *testing.T) {
	table := Table{
		Columns: []Column{{Header: "name"}, {Header: "status"}, {Header: "ref", Wide: true}, {Header: "age"}},
		Rows: [][]string{
			{"release-check", "RUNNING", "main", "14m"},
			{"smoke", "\x1b[32mPASSED\x1b[0m", "", "5d"},
		},
	}
	tests := []struct {
		name string
		wide bool
		want string
	}{
		{
			name: "table hides the wide columns and fills an empty cell",
			want: "NAME            STATUS    AGE\n" +
				"release-check   RUNNING   14m\n" +
				"smoke           \x1b[32mPASSED\x1b[0m    5d\n",
		},
		{
			name: "wide shows them",
			wide: true,
			want: "NAME            STATUS    REF      AGE\n" +
				"release-check   RUNNING   main     14m\n" +
				"smoke           \x1b[32mPASSED\x1b[0m    <none>   5d\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			err := table.Write(&out, tt.wide)

			// Assert
			require.NoError(t, err)
			assert.Equal(t, tt.want, out.String())
		})
	}
}

func TestWriteNames(t *testing.T) {
	// Arrange
	var out bytes.Buffer

	// Act
	err := WriteNames(&out, "scenario", []string{"a", "b"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "scenario/a\nscenario/b\n", out.String())
}

func TestWriteDocument(t *testing.T) {
	raw := []byte(`[{"name":"release-check","status":"RUNNING","scenarios":{"passed":14,"rate":0.5},"done":false,"ref":null}]`)
	tests := []struct {
		name    string
		format  Format
		want    string
		wantMsg string
	}{
		{
			name:   "json, indented",
			format: FormatJSON,
			want:   "[\n  {\n    \"name\": \"release-check\",\n    \"status\": \"RUNNING\",\n    \"scenarios\": {\n      \"passed\": 14,\n      \"rate\": 0.5\n    },\n    \"done\": false,\n    \"ref\": null\n  }\n]\n",
		},
		{
			name:   "yaml, in the API's order",
			format: FormatYAML,
			want:   "- name: release-check\n  status: RUNNING\n  scenarios:\n    passed: 14\n    rate: 0.5\n  done: false\n  ref: null\n",
		},
		{name: "a table is no document", format: FormatTable, wantMsg: "print: table is not a document format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			err := WriteDocument(&out, tt.format, raw)

			// Assert
			if tt.wantMsg != "" {
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, out.String())
		})
	}
}

func TestStyle(t *testing.T) {
	tests := []struct {
		name       string
		style      Style
		state      string
		wantWord   string
		wantStatus string
	}{
		{name: "COMPLETE reads PASSED", state: "COMPLETE", wantWord: "PASSED", wantStatus: "✓ PASSED"},
		{name: "STOPPED reads CANCELLED", state: "STOPPED", wantWord: "CANCELLED", wantStatus: "⊘ CANCELLED"},
		{name: "a failed scenario", state: "FAILED", wantWord: "FAILED", wantStatus: "✗ FAILED"},
		{name: "an unknown state keeps its word", state: "LOST", wantWord: "LOST", wantStatus: "LOST"},
		{name: "colour wraps the word", style: Style{Color: true}, state: "FAILED", wantWord: "\x1b[31mFAILED\x1b[0m", wantStatus: "✗ \x1b[31mFAILED\x1b[0m"},
		{name: "a word with no colour stays plain", style: Style{Color: true}, state: "PENDING", wantWord: "PENDING", wantStatus: "· PENDING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			word, status := tt.style.Word(tt.state), tt.style.Status(tt.state)

			// Assert
			assert.Equal(t, tt.wantWord, word)
			assert.Equal(t, tt.wantStatus, status)
		})
	}
}

func TestNewStyle(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })
	tests := []struct {
		name    string
		out     func() any
		noColor bool
		env     string
	}{
		{name: "a buffer is no terminal", out: func() any { return &bytes.Buffer{} }},
		{name: "a file is no terminal", out: func() any { return file }},
		{name: "--no-color", out: func() any { return os.Stdout }, noColor: true},
		{name: "NO_COLOR", out: func() any { return os.Stdout }, env: "1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			t.Setenv("NO_COLOR", tt.env)
			out, ok := tt.out().(interface{ Write([]byte) (int, error) })
			require.True(t, ok)

			// Act
			got := NewStyle(out, tt.noColor)

			// Assert
			assert.False(t, got.Color)
		})
	}
}
