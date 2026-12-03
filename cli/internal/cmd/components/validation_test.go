package components

import (
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var errWrite = errors.New("broken pipe")

func TestWriteValidation(t *testing.T) {
	ok := &executionusecase.ValidateResult{State: "OK", Feature: []executionusecase.ValidateFeature{{Path: "a.feature", NumberOfScenarios: 2}}}
	writesTo := func(w *MockBasedWriter, out *bytes.Buffer) { w.On("Write", mock.Anything).Return(out.Write) }
	failing := func(w *MockBasedWriter, _ *bytes.Buffer) { w.On("Write", mock.Anything).Return(0, errWrite) }
	tests := []struct {
		name    string
		result  *executionusecase.ValidateResult
		setup   func(w *MockBasedWriter, out *bytes.Buffer)
		want    string
		wantErr error
		wantMsg string
	}{
		{name: "ok", result: ok, setup: writesTo, want: "OK\n"},
		{
			name: "invalid with two problems in two features",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "a.feature", Problem: []executionusecase.ValidateProblem{{Type: "SYNTAX", Line: 3, Reason: "expected a step"}}},
				{Path: "b/c.feature", Problem: []executionusecase.ValidateProblem{{Type: "UNDEFINED-STEP", Line: 14, Reason: `no sentence matches "x"`}}},
			}},
			want:  "INVALID\na.feature:3 SYNTAX expected a step\nb/c.feature:14 UNDEFINED-STEP no sentence matches \"x\"\n",
			setup: writesTo,
		},
		{
			name: "a multi-line reason is one line",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "a.feature", Problem: []executionusecase.ValidateProblem{{Type: "GROUP", Line: 4, Reason: "first\nsecond\r\nthird"}}},
			}},
			want:  "INVALID\na.feature:4 GROUP first second third\n",
			setup: writesTo,
		},
		{
			name: "line zero names the file alone",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "a.feature", Problem: []executionusecase.ValidateProblem{{Type: "SYNTAX", Reason: "parser: no such file"}}},
			}},
			want:  "INVALID\na.feature SYNTAX parser: no such file\n",
			setup: writesTo,
		},
		{
			name: "a feature with no problem prints nothing",
			result: &executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{
				{Path: "a.feature", NumberOfScenarios: 1},
				{Path: "b.feature", Problem: []executionusecase.ValidateProblem{{Type: "INVALID-VALUE", Line: 5, Reason: "refused"}}},
			}},
			want:  "INVALID\nb.feature:5 INVALID-VALUE refused\n",
			setup: writesTo,
		},
		{name: "a writer that fails", result: ok, setup: failing, wantErr: errWrite, wantMsg: "print validation: broken pipe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer
			w := &MockBasedWriter{}
			tt.setup(w, &out)

			// Act
			err := WriteValidation(w, tt.result)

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
