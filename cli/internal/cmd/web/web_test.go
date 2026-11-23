package web

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/usecase"
)

const samplePath = "../../usecase/testdata/vocabulary.yaml"

func sample(t *testing.T) usecase.Vocabulary {
	t.Helper()
	b, err := os.ReadFile(samplePath)
	require.NoError(t, err)
	var doc usecase.Vocabulary
	require.NoError(t, yaml.Unmarshal(b, &doc))
	require.NotEmpty(t, doc.Spec.Sentences)
	return doc
}

var embedded = regexp.MustCompile(`(?s)<script id="vocabulary" type="application/json">(.*?)</script>`)

// embeddedDocument is the document as the page carries it, decoded.
func embeddedDocument(t *testing.T, page string) any {
	t.Helper()
	m := embedded.FindStringSubmatch(page)
	require.Len(t, m, 2, "the page embeds the document")
	var got any
	require.NoError(t, json.Unmarshal([]byte(m[1]), &got))
	return got
}

func asJSON(t *testing.T, doc any) any {
	t.Helper()
	b, err := json.Marshal(doc)
	require.NoError(t, err)
	var v any
	require.NoError(t, json.Unmarshal(b, &v))
	return v
}

// asEmbedded is s as the page's embedded document writes it: a JSON string's content,
// with / escaped.
func asEmbedded(t *testing.T, s string) string {
	t.Helper()
	b, err := json.Marshal(s)
	require.NoError(t, err)
	return strings.ReplaceAll(string(b[1:len(b)-1]), "/", `\/`)
}

func TestRender(t *testing.T) {
	doc := sample(t)
	hostile := map[string]any{
		"metadata": map[string]any{"cli": map[string]any{"version": "1.0.0"}},
		"spec": map[string]any{"sentences": []any{
			map[string]any{"keyword": "Then", "text": `</script><script>alert(1)</script> & <!--`},
		}},
	}

	tests := []struct {
		name   string
		doc    any
		assert func(t *testing.T, page string, err error)
	}{
		{
			name: "the sample is self-contained and lists every sentence",
			doc:  doc,
			assert: func(t *testing.T, page string, err error) {
				require.NoError(t, err)
				assert.NotRegexp(t, `(?i)https?://`, page)
				assert.NotRegexp(t, `(?i)<link|\ssrc=|@import|[^a-z]url\(`, page)
				for _, s := range doc.Spec.Sentences {
					assert.Contains(t, page, asEmbedded(t, s.Text))
				}
			},
		},
		{
			name: "the page carries the document unchanged",
			doc:  doc,
			assert: func(t *testing.T, page string, err error) {
				require.NoError(t, err)
				assert.Equal(t, asJSON(t, doc), embeddedDocument(t, page))
			},
		},
		{
			name: "the header names the version, the repository and the engine",
			doc:  doc,
			assert: func(t *testing.T, page string, err error) {
				require.NoError(t, err)
				assert.Contains(t, page, ">v1.0.0<")
				assert.Contains(t, page, ">repository: gitlab<")
				assert.Contains(t, page, ">engine: gitlab-ci<")
			},
		},
		{
			name: "markup in the document stays data",
			doc:  hostile,
			assert: func(t *testing.T, page string, err error) {
				require.NoError(t, err)
				assert.Equal(t, 2, strings.Count(page, "</script>"), "only the page's own scripts close")
				assert.NotContains(t, page, "<!--")
				assert.Equal(t, asJSON(t, hostile), embeddedDocument(t, page))
			},
		},
		{
			name: "a document that is not JSON is an error",
			doc:  make(chan int),
			assert: func(t *testing.T, _ string, err error) {
				assert.ErrorContains(t, err, "web:")
			},
		},
		{
			name: "a document that is not an object is an error",
			doc:  []string{"a"},
			assert: func(t *testing.T, _ string, err error) {
				assert.ErrorContains(t, err, "web:")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out bytes.Buffer

			// Act
			err := Render(&out, tt.doc)

			// Assert
			tt.assert(t, out.String(), err)
		})
	}
}
