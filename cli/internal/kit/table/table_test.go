package table

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

var (
	name   = Column{Name: "name", Required: true}
	status = Column{Name: "status"}
	stage  = Column{Name: "stage"}
)

// build builds a table from its rows, the header first.
func build(rows ...[]string) notation.Table {
	if len(rows) == 0 {
		return notation.Table{}
	}
	return notation.Table{Header: rows[0], Rows: rows[1:]}
}

func TestReadByHeader(t *testing.T) {
	tests := []struct {
		name  string
		table notation.Table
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
			got, err := Read(in, name, status, stage)

			// Assert
			require.NoError(t, err)
			rows := make([]map[string]string, 0)
			for _, r := range got.Rows() {
				rows = append(rows, map[string]string{"name": r.Value("name"), "status": r.Value("status"), "stage": r.Value("stage")})
			}
			assert.Equal(t, tt.want, rows)
		})
	}
}

func TestReadRejectsATable(t *testing.T) {
	tests := []struct {
		name  string
		table notation.Table
	}{
		{"no table", notation.Table{}},
		{"an empty header", notation.Table{Header: []string{}, Rows: [][]string{{"build"}}}},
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
			_, err := Read(in, name, status, stage)

			// Assert
			require.ErrorIs(t, err, ErrInvalid)
		})
	}
}

func TestTableHas(t *testing.T) {
	// Arrange
	tbl, err := Read(build([]string{"name", "status"}), name, status, stage)
	require.NoError(t, err)

	// Act
	has := map[string]bool{"name": tbl.has("name"), "status": tbl.has("status"), "stage": tbl.has("stage")}

	// Assert
	assert.Equal(t, map[string]bool{"name": true, "status": true, "stage": false}, has)
}

func TestTableRowsIsACopy(t *testing.T) {
	// Arrange
	tbl, err := Read(build([]string{"name"}, []string{"build"}), name)
	require.NoError(t, err)

	// Act
	tbl.Rows()[0] = Row{}

	// Assert
	assert.Equal(t, "build", tbl.Rows()[0].Value("name"))
}
