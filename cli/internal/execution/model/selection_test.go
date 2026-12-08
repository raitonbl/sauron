package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSelection(t *testing.T) {
	tests := []struct {
		name    string
		entries []string
		want    Selection
		wantErr string
	}{
		{name: "none selects every scenario", entries: nil, want: nil},
		{name: "a whole file", entries: []string{"a.feature"}, want: Selection{"a.feature": nil}},
		{name: "a scenario by name", entries: []string{"a.feature:Deploy"}, want: Selection{"a.feature": {"Deploy"}}},
		{
			name:    "split at the first .feature:",
			entries: []string{"a.feature:Reads b.feature: twice"},
			want:    Selection{"a.feature": {"Reads b.feature: twice"}},
		},
		{name: "a name repeated once", entries: []string{"a.feature:X", "a.feature:X"}, want: Selection{"a.feature": {"X"}}},
		{name: "a file entry wins over a later name", entries: []string{"a.feature", "a.feature:X"}, want: Selection{"a.feature": nil}},
		{name: "a file entry wins over an earlier name", entries: []string{"a.feature:X", "a.feature"}, want: Selection{"a.feature": nil}},
		{
			name:    "a file in a sub-folder, apart from the root's file of that name",
			entries: []string{"sub/a.feature", "sub/b.feature:Deploy", "a.feature:X"},
			want:    Selection{"sub/a.feature": nil, "sub/b.feature": {"Deploy"}, "a.feature": {"X"}},
		},
		{
			name:    "every refused entry, each quoted",
			entries: []string{"a.txt", `dir\a.feature:X`, "../x.feature", "a/b/c.feature", "/a.feature", "./a.feature", "a.feature:", "b.feature"},
			wantErr: `"a.txt": neither <file>.feature nor <file>.feature:<scenario name>` + "\n" +
				`"dir\\a.feature:X": a feature file's name, or a folder of the project and the name, / separated` + "\n" +
				`"../x.feature": a feature file's name, or a folder of the project and the name, / separated` + "\n" +
				`"a/b/c.feature": a feature file's name, or a folder of the project and the name, / separated` + "\n" +
				`"/a.feature": a feature file's name, or a folder of the project and the name, / separated` + "\n" +
				`"./a.feature": a feature file's name, or a folder of the project and the name, / separated` + "\n" +
				`"a.feature:": no scenario name after the colon`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ParseSelection(tt.entries)

			// Assert
			if tt.wantErr != "" {
				assert.Nil(t, got)
				assert.EqualError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSelectionSelects(t *testing.T) {
	s := Selection{"a.feature": nil, "b.feature": {"Deploy"}}
	tests := []struct {
		name         string
		selection    Selection
		file         string
		scenario     string
		wantFile     bool
		wantScenario bool
	}{
		{name: "nil selects every file", selection: nil, file: "c.feature", scenario: "X", wantFile: true, wantScenario: true},
		{name: "a whole file", selection: s, file: "a.feature", scenario: "X", wantFile: true, wantScenario: true},
		{name: "a named scenario", selection: s, file: "b.feature", scenario: "Deploy", wantFile: true, wantScenario: true},
		{name: "another scenario of a named file", selection: s, file: "b.feature", scenario: "Rollback", wantFile: true, wantScenario: false},
		{name: "a file not named", selection: s, file: "c.feature", scenario: "Deploy", wantFile: false, wantScenario: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			gotFile := tt.selection.SelectsFile(tt.file)
			gotScenario := tt.selection.Selects(tt.file, tt.scenario)

			// Assert
			assert.Equal(t, tt.wantFile, gotFile)
			assert.Equal(t, tt.wantScenario, gotScenario)
		})
	}
}

func TestSelectionCheck(t *testing.T) {
	names := map[string][]string{"a.feature": {"Deploy", "Rollback"}, "b.feature": nil}
	tests := []struct {
		name      string
		selection Selection
		wantErr   string
	}{
		{name: "nil", selection: nil},
		{name: "files and names found", selection: Selection{"a.feature": {"Deploy"}, "b.feature": nil}},
		{
			name:      "every unknown file and name, quoted as written",
			selection: Selection{"a.feature": {"Deploy", "Upgrade"}, "c.feature": nil, "d.feature": {"X"}},
			wantErr: `"a.feature:Upgrade": no scenario named "Upgrade" in a.feature` + "\n" +
				`"c.feature": no feature file c.feature in the project` + "\n" +
				`"d.feature:X": no feature file d.feature in the project`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := tt.selection.Check(names)

			// Assert
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}
