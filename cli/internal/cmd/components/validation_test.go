package components

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

var errWrite = errors.New("broken pipe")

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestWriteValidation(t *testing.T) {
	ok := &usecase.ValidateResult{State: usecase.ValidationOK, Feature: []usecase.ValidateFeature{{Path: "a.feature", NumberOfScenarios: 2}}}
	tests := []struct {
		name    string
		result  *usecase.ValidateResult
		failing bool
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "ok", result: ok, want: "OK\n"},
		{
			name: "invalid with two problems in two features",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "a.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemSyntax, Line: 3, Reason: "expected a step"}}},
				{Path: "b/c.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemUndefinedStep, Line: 14, Reason: `no sentence matches "x"`}}},
			}},
			want: "INVALID\na.feature:3 SYNTAX expected a step\nb/c.feature:14 UNDEFINED-STEP no sentence matches \"x\"\n",
		},
		{
			name: "a multi-line reason is one line",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "a.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemGroup, Line: 4, Reason: "first\nsecond\r\nthird"}}},
			}},
			want: "INVALID\na.feature:4 GROUP first second third\n",
		},
		{
			name: "line zero names the file alone",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "a.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemSyntax, Reason: "parser: no such file"}}},
			}},
			want: "INVALID\na.feature SYNTAX parser: no such file\n",
		},
		{
			name: "a feature with no problem prints nothing",
			result: &usecase.ValidateResult{State: usecase.ValidationInvalid, Feature: []usecase.ValidateFeature{
				{Path: "a.feature", NumberOfScenarios: 1},
				{Path: "b.feature", Problem: []usecase.ValidateProblem{{Type: usecase.ProblemInvalidValue, Line: 5, Reason: "refused"}}},
			}},
			want: "INVALID\nb.feature:5 INVALID-VALUE refused\n",
		},
		{name: "a writer that fails", result: ok, failing: true, wantErr: errWrite, wantMsg: "print validation: broken pipe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			var err error
			if tt.failing {
				err = WriteValidation(failingWriter{}, tt.result)
			} else {
				err = WriteValidation(&out, tt.result)
			}

			// Assert
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.EqualError(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, out.String())
		})
	}
}
