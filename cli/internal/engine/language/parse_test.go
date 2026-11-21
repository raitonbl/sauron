package language

import (
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestParse(t *testing.T) {
	fs := afero.NewMemMapFs()
	for path, content := range map[string]string{
		"deploy.feature": "Feature: Deploy\n  Scenario Outline: Deploy on <service>\n    Given service \"<service>\"\n\n    Examples:\n      | service         |\n      | internal-gitlab |\n      | github-org      |\n",
		"empty.feature":  "",
		"broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	} {
		require.NoError(t, afero.WriteFile(fs, path, []byte(content), 0o600))
	}
	tests := []struct {
		name      string
		path      string
		wantNames []string
		wantErr   string
	}{
		{name: "an outline compiles one scenario per row", path: "deploy.feature", wantNames: []string{"Deploy on internal-gitlab", "Deploy on github-org"}},
		{name: "an empty file has no scenario", path: "empty.feature"},
		{name: "a syntax error names the file", path: "broken.feature", wantErr: "language: broken.feature"},
		{name: "a missing file", path: "absent.feature", wantErr: "language: open absent.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := Source{Path: tt.path, Rel: tt.path}

			// Act
			got, err := Parse(t.Context(), fs, src)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, src, got.Source)
			var names []string
			for _, p := range got.Pickles {
				names = append(names, p.Name)
			}
			assert.Equal(t, tt.wantNames, names)
		})
	}
}

func TestParseSpan(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantStatus codes.Code
	}{
		{name: "a parsed file", content: "Feature: f\n  Scenario: s\n    Given a step\n", wantStatus: codes.Unset},
		{name: "a file that does not parse", content: "not gherkin at all\n", wantStatus: codes.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			recorder := tracetest.NewSpanRecorder()
			previous := otel.GetTracerProvider()
			otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
			t.Cleanup(func() { otel.SetTracerProvider(previous) })
			fs := afero.NewMemMapFs()
			require.NoError(t, afero.WriteFile(fs, "a.feature", []byte(tt.content), 0o644))

			// Act
			_, _ = Parse(t.Context(), fs, Source{Path: "a.feature", Rel: "a.feature"})

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "parse", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("hecate.feature.path", "a.feature"))
		})
	}
}
