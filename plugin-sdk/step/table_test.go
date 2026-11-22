package step

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	nameColumn   = Column{Name: "name", Required: true}
	statusColumn = Column{Name: "status"}
	stageColumn  = Column{Name: "stage"}
)

// build builds a table from its rows, the header first.
func build(rows ...[]string) Table {
	if len(rows) == 0 {
		return Table{}
	}
	return Table{Header: rows[0], Rows: rows[1:]}
}

func TestReadByHeader(t *testing.T) {
	tests := []struct {
		name  string
		table Table
		want  []map[string]string
	}{
		{
			name:  "columns in the documented order",
			table: build([]string{"name", "status"}, []string{"build", "SUCCEEDED"}),
			want:  []map[string]string{{"name": "build", "status": "SUCCEEDED", "stage": ""}},
		},
		{
			name:  "columns in another order",
			table: build([]string{"status", "stage", "name"}, []string{"FAILED", "test", "unit"}),
			want:  []map[string]string{{"name": "unit", "status": "FAILED", "stage": "test"}},
		},
		{
			name:  "an optional column left out reads empty",
			table: build([]string{"name"}, []string{"build"}, []string{"deploy"}),
			want:  []map[string]string{{"name": "build", "status": "", "stage": ""}, {"name": "deploy", "status": "", "stage": ""}},
		},
		{
			name:  "an empty optional cell reads empty",
			table: build([]string{"name", "status"}, []string{"build", ""}),
			want:  []map[string]string{{"name": "build", "status": "", "stage": ""}},
		},
		{name: "a header and no rows", table: build([]string{"name"}), want: []map[string]string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.table

			// Act
			got, err := in.Read(nameColumn, statusColumn, stageColumn)

			// Assert
			require.NoError(t, err)
			rows := make([]map[string]string, 0)
			for _, r := range got {
				rows = append(rows, map[string]string{"name": r.Value("name"), "status": r.Value("status"), "stage": r.Value("stage")})
			}
			assert.Equal(t, tt.want, rows)
		})
	}
}

func TestReadRejectsATable(t *testing.T) {
	tests := []struct {
		name  string
		table Table
	}{
		{"no table", Table{}},
		{"an empty header", Table{Header: []string{}, Rows: [][]string{{"build"}}}},
		{"an unknown column", build([]string{"name", "color"})},
		{"a repeated column", build([]string{"name", "name"})},
		{"the required column missing", build([]string{"status"})},
		{"an empty required cell", build([]string{"name", "status"}, []string{"", "SUCCEEDED"})},
		{"a row of the wrong width", build([]string{"name", "status"}, []string{"build"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			in := tt.table

			// Act
			_, err := in.Read(nameColumn, statusColumn, stageColumn)

			// Assert
			require.ErrorIs(t, err, ErrTable)
		})
	}
}

func TestReadRowsAreIndependentOfTheTable(t *testing.T) {
	// Arrange
	in := build([]string{"name"}, []string{"build"})
	rows, err := in.Read(nameColumn)
	require.NoError(t, err)

	// Act
	in.Rows[0][0] = "changed"

	// Assert
	assert.Equal(t, "build", rows[0].Value("name"))
}
