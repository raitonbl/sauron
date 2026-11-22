package workflow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/internal/kit/table"
	"github.com/delfimarime/hecate/plugin-sdk/notation"
)

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) notation.Table {
	return notation.Table{Header: rows[0], Rows: rows[1:]}
}

func TestReadVariables(t *testing.T) {
	tests := []struct {
		name    string
		table   notation.Table
		want    []Variable
		wantErr error
	}{
		{name: "no table"},
		{
			name:  "rows in order",
			table: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", "true"}),
			want:  []Variable{{"TARGET", "staging"}, {"DRY_RUN", "true"}},
		},
		{name: "a name with no value", table: gherkinTable([]string{"name"}, []string{"FLAG"}), want: []Variable{{Name: "FLAG"}}},
		{name: "no name column", table: gherkinTable([]string{"key", "value"}), wantErr: table.ErrInvalid},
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
		table   notation.Table
		want    []string
		wantErr error
	}{
		{name: "rows in order", table: gherkinTable([]string{"artifact"}, []string{"report"}, []string{"sbom"}), want: []string{"report", "sbom"}},
		{name: "no artifact column", table: gherkinTable([]string{"name"}), wantErr: table.ErrInvalid},
		{name: "no table", wantErr: table.ErrInvalid},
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
