package table

import (
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	name   = Column{Name: "name", Required: true}
	status = Column{Name: "status"}
	stage  = Column{Name: "stage"}
)

// build builds a godog table from its rows, the header first.
func build(rows ...[]string) *godog.Table {
	t := &godog.Table{}
	for _, r := range rows {
		row := &messages.PickleTableRow{}
		for _, v := range r {
			row.Cells = append(row.Cells, &messages.PickleTableCell{Value: v})
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

func TestReadByHeader(t *testing.T) {
	tests := []struct {
		name  string
		table *godog.Table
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
		table *godog.Table
	}{
		{"no table", nil},
		{"an empty table", build()},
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
	has := map[string]bool{"name": tbl.Has("name"), "status": tbl.Has("status"), "stage": tbl.Has("stage")}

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
