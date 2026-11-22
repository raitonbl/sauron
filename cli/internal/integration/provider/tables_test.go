package provider

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/plugin-sdk/step"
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
