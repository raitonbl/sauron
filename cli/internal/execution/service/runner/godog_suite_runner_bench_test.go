package runner

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/execution/model"
)

func BenchmarkNewGodogSuiteInput(b *testing.B) {
	for _, scenarios := range []int{100, 500, 1000} {
		b.Run(fmt.Sprintf("scenarios=%d", scenarios), func(b *testing.B) {
			s := suiteOfScenarios(b, scenarios)
			in, err := newGodogSuiteInput(s)
			require.NoError(b, err)
			require.Equal(b, scenarios, in.scenariosWithSteps)
			b.ResetTimer()
			for b.Loop() {
				_, _ = newGodogSuiteInput(s)
			}
		})
	}
}

func suiteOfScenarios(tb testing.TB, scenarios int) suite {
	tb.Helper()
	features := make([]model.FeatureFile, 0, scenarios/5)
	for i := 0; i < scenarios/5; i++ {
		var content strings.Builder
		content.WriteString("Feature: f\n")
		for j := range 5 {
			fmt.Fprintf(&content, "  Scenario: s%d\n", j)
			for k := range 6 {
				fmt.Fprintf(&content, "    Given step %d\n", k)
			}
		}
		features = append(features, newFeature(tb, fmt.Sprintf("features/f%03d.feature", i), content.String()))
	}
	return suiteOf(tb, features...)
}
