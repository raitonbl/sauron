package service

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"
)

func TestParse(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"deploy.feature": "Feature: Deploy\n  Scenario Outline: Deploy on <service>\n    Given service \"<service>\"\n\n    Examples:\n      | service         |\n      | internal-gitlab |\n      | github-org      |\n",
		"empty.feature":  "",
		"broken.feature": "Feature: x\n  Scenario: y\n    Given a\n    this line is not a step\n",
	})
	tests := []struct {
		name      string
		path      string
		wantNames []string
		wantMsg   string
	}{
		{name: "an outline compiles one scenario per row", path: "deploy.feature", wantNames: []string{"Deploy on internal-gitlab", "Deploy on github-org"}},
		{name: "an empty file has no scenario", path: "empty.feature"},
		{name: "a syntax error names the file", path: "broken.feature", wantMsg: "parser: " + filepath.Join(dir, "broken.feature")},
		{name: "a missing file", path: "absent.feature", wantMsg: "parser: open " + filepath.Join(dir, "absent.feature")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			src := Source{Path: filepath.Join(dir, tt.path)}

			// Act
			got, err := NewParser(noop.NewTracerProvider().Tracer("")).Parse(t.Context(), src)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			path := filepath.Join(writeFiles(t, map[string]string{"a.feature": tt.content}), "a.feature")

			// Act
			_, _ = NewParser(tp.Tracer("")).Parse(t.Context(), Source{Path: path})

			// Assert
			spans := recorder.Ended()
			require.Len(t, spans, 1)
			assert.Equal(t, "parse", spans[0].Name())
			assert.Equal(t, tt.wantStatus, spans[0].Status().Code)
			assert.Contains(t, spans[0].Attributes(), attribute.String("sauron.feature.path", path))
		})
	}
}
