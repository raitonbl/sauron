package workflow

import (
	"testing"

	"github.com/cucumber/godog"
	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/table"
)

// gherkinTable builds a sentence table from its rows, the header first.
func gherkinTable(rows ...[]string) *godog.Table {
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

func TestReadParameters(t *testing.T) {
	tests := []struct {
		name    string
		table   *godog.Table
		want    []Parameter
		wantErr error
	}{
		{name: "no table"},
		{
			name:  "rows in order",
			table: gherkinTable([]string{"name", "value"}, []string{"TARGET", "staging"}, []string{"DRY_RUN", "true"}),
			want:  []Parameter{{"TARGET", "staging"}, {"DRY_RUN", "true"}},
		},
		{name: "a name with no value", table: gherkinTable([]string{"name"}, []string{"FLAG"}), want: []Parameter{{Name: "FLAG"}}},
		{name: "no name column", table: gherkinTable([]string{"key", "value"}), wantErr: table.ErrInvalid},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			params := tt.table

			// Act
			got, err := ReadParameters(params)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		table   *godog.Table
		want    []string
		wantErr error
	}{
		{name: "rows in order", table: gherkinTable([]string{"artifact"}, []string{"report"}, []string{"sbom"}), want: []string{"report", "sbom"}},
		{name: "no artifact column", table: gherkinTable([]string{"name"}), wantErr: table.ErrInvalid},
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
