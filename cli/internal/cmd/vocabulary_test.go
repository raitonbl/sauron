package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v3"

	"github.com/delfimarime/sauron/cli/internal/usecase"
	usecasemock "github.com/delfimarime/sauron/cli/internal/usecase/mock"
)

var sampleVocabulary = &usecase.VocabularyResult{
	APIVersion: "sauron.delfimarime.github.io/v1alpha1",
	Kind:       "Vocabulary",
	Metadata:   usecase.VocabularyMetadata{CLI: usecase.VocabularyCLI{Version: "0.0.1-SNAPSHOT", Hash: "abc"}, Repository: "gitlab", Engine: "ci"},
	Spec: usecase.VocabularySpec{
		Types:         []usecase.VocabularyType{{Name: "string", Description: "Quoted text", Schema: map[string]any{"type": "string"}, Builtin: true}},
		DynamicValues: []usecase.VocabularyDynamicValue{{Path: ".Git.Branch", Description: "the branch"}},
		Sentences:     []usecase.VocabularySentence{{Keyword: "Given", Text: "a <branch>", Source: "core", Parameters: []usecase.VocabularyParameter{}}},
	},
}

// newVocabularyWorkspace writes a configuration whose engine is the repository's own
// CI, and returns its path.
func newVocabularyWorkspace(t *testing.T) (cfg, dir string) {
	t.Helper()
	dir = t.TempDir()
	cfg = filepath.Join(dir, "sauron.yaml")
	require.NoError(t, os.WriteFile(cfg, []byte(testConfigHeader+`spec:
  repository:
    kind: gitlab
    url: https://gitlab.local
    token: t
  engines:
    ci:
      $ref: repository
      default: true
    argo:
      kind: argo-workflows
      url: https://argo.local
      namespace: ci
      refParameter: git-ref
`), 0o600))
	return cfg, dir
}

// TestNewVocabularyCmd drives the command from its flags to its output, through the
// real graph on the operating system's filesystem.
func TestNewVocabularyCmd(t *testing.T) {
	cfg, dir := newVocabularyWorkspace(t)
	file := func(name string) string { return filepath.Join(dir, name) }
	tests := []struct {
		name       string
		args       []string
		wantOut    func(t *testing.T, out string)
		wantFile   string
		wantInFile func(t *testing.T, content string)
		wantErr    string
	}{
		{
			name: "json to the output",
			args: []string{"--config", cfg, "--format", "json"},
			wantOut: func(t *testing.T, out string) {
				var doc map[string]any
				require.NoError(t, json.Unmarshal([]byte(out), &doc))
				assert.Equal(t, "Vocabulary", doc["kind"])
				assert.Equal(t, map[string]any{"cli": map[string]any{"version": "0.0.1-SNAPSHOT", "hash": "abc"}, "repository": "gitlab", "engine": "ci"}, doc["metadata"])
			},
		},
		{
			name: "yaml to the output, through the alias",
			args: []string{"--config", cfg, "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				var doc map[string]any
				require.NoError(t, yaml.Unmarshal([]byte(out), &doc))
				assert.Equal(t, "Vocabulary", doc["kind"])
			},
		},
		{
			name:     "json to a file leaves the output empty",
			args:     []string{"--config", cfg, "--format", "json", file("v.json")},
			wantOut:  func(t *testing.T, out string) { assert.Empty(t, out) },
			wantFile: file("v.json"),
			wantInFile: func(t *testing.T, content string) {
				assert.True(t, json.Valid([]byte(content)))
			},
		},
		{
			name:     "html to a file writes the page",
			args:     []string{"--config", cfg, file("v.html")},
			wantOut:  func(t *testing.T, out string) { assert.Empty(t, out) },
			wantFile: file("v.html"),
			wantInFile: func(t *testing.T, content string) {
				assert.Contains(t, content, "<!doctype html>")
				assert.Contains(t, content, `"kind":"Vocabulary"`)
			},
		},
		{
			name: "--engine selects an engine that is not Git",
			args: []string{"--config", cfg, "--engine", "argo", "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				assert.Contains(t, out, "engine: argo")
				assert.NotContains(t, out, "on the merge request")
			},
		},
		{
			name: "--repository-kind overrides the configuration",
			args: []string{"--config", cfg, "--repository-kind", "github", "--format", "yaml"},
			wantOut: func(t *testing.T, out string) {
				assert.Contains(t, out, "repository: github")
			},
		},
		{name: "no engine is an error", args: []string{"--format", "json"}, wantErr: "the vocabulary depends on the engine; set --engine"},
		{name: "an unknown format is an error", args: []string{"--config", cfg, "--format", "xml"}, wantErr: `unknown format "xml": use html, json or yaml`},
		{name: "two files are too many", args: []string{"--config", cfg, "a", "b"}, wantErr: "accepts at most 1 arg(s)"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b"}, wantErr: "unknown flag: --parameter"},
		{name: "--repository-url is unknown", args: []string{"--repository-url", "u"}, wantErr: "unknown flag: --repository-url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewVocabularyCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.wantOut(t, out)
			if tt.wantFile != "" {
				content, err := os.ReadFile(tt.wantFile)
				require.NoError(t, err)
				tt.wantInFile(t, string(content))
			}
		})
	}
}

// TestNewVocabularyCmdConfiguration checks vocabulary declares no requirement, so a
// repository with no token is fine, and a bad configuration is one error line.
func TestNewVocabularyCmdConfiguration(t *testing.T) {
	noToken := newTokenlessConfig(t)
	t.Run("no repository token", func(t *testing.T) {
		// Arrange
		c := NewVocabularyCmd(build)

		// Act
		out, err := execute(t, c, "--config", noToken, "--format", "json")

		// Assert
		require.NoError(t, err)
		assert.Contains(t, out, `"kind": "Vocabulary"`)
	})
	t.Run("a bad override", func(t *testing.T) {
		// Arrange
		c := NewVocabularyCmd(build)
		c.SilenceUsage = true

		// Act
		_, errOut, err := executeWithErr(t, c, "--set", "no-equals")

		// Assert
		assertOneLineError(t, errOut, err, `config: override "no-equals" is not key=value`)
	})
}

// newVocabularyUseCase answers the sample, or err.
func newVocabularyUseCase(err error) *usecasemock.MockBasedUseCase[usecase.VocabularyRequest, *usecase.VocabularyResult] {
	uc := &usecasemock.MockBasedUseCase[usecase.VocabularyRequest, *usecase.VocabularyResult]{}
	doc := sampleVocabulary
	if err != nil {
		doc = nil
	}
	uc.On("Execute", mock.Anything, usecase.VocabularyRequest{}).Return(doc, err).Maybe()
	return uc
}

func TestVocabularyWithOutput(t *testing.T) {
	tests := []struct {
		name     string
		output   vocabularyOutput
		ucErr    error
		writeErr error
		want     []string
		wantErr  string
	}{
		{name: "json goes to the output", output: vocabularyOutput{format: formatJSON}, want: []string{`"apiVersion": "sauron.delfimarime.github.io/v1alpha1"`, `"text": "a <branch>"`}},
		{name: "yaml goes to the output", output: vocabularyOutput{format: formatYAML}, want: []string{"apiVersion: sauron.delfimarime.github.io/v1alpha1\n", "  engine: ci\n"}},
		{name: "the output cannot be written", output: vocabularyOutput{format: formatJSON}, writeErr: errWrite, wantErr: "print vocabulary: broken pipe"},
		{name: "an unknown format", output: vocabularyOutput{format: "xml"}, wantErr: `unknown format "xml"`},
		{name: "use case error", output: vocabularyOutput{format: formatJSON}, ucErr: errBoom, wantErr: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newVocabularyUseCase(tt.ucErr)
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := vocabularyWith(t.Context(), out, uc, afero.NewMemMapFs(), tt.output)

			// Assert
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			for _, w := range tt.want {
				assert.Contains(t, written.String(), w)
			}
		})
	}
}

func TestVocabularyWithFile(t *testing.T) {
	tests := []struct {
		name    string
		output  vocabularyOutput
		fs      afero.Fs
		want    string
		wantErr string
	}{
		{name: "yaml takes the place of the output", output: vocabularyOutput{format: formatYAML, file: "out/v.yaml"}, fs: afero.NewMemMapFs(), want: "kind: Vocabulary\n"},
		{name: "html writes the page", output: vocabularyOutput{format: formatHTML, file: "v.html"}, fs: afero.NewMemMapFs(), want: "<!doctype html>"},
		{name: "the file cannot be written", output: vocabularyOutput{format: formatJSON, file: "v.json"}, fs: afero.NewReadOnlyFs(afero.NewMemMapFs()), wantErr: "write v.json"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out, written := newWriter(t, nil)

			// Act
			err := vocabularyWith(t.Context(), out, newVocabularyUseCase(nil), tt.fs, tt.output)

			// Assert
			assert.Empty(t, written.String())
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			content, err := afero.ReadFile(tt.fs, tt.output.file)
			require.NoError(t, err)
			assert.Contains(t, string(content), tt.want)
		})
	}
}

func TestVocabularyWithServes(t *testing.T) {
	// Arrange
	uc := newVocabularyUseCase(nil)
	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)

	// Act
	go func() {
		done <- vocabularyWith(ctx, pw, uc, afero.NewMemMapFs(), vocabularyOutput{format: formatHTML, addr: "127.0.0.1:0"})
	}()
	url, err := bufio.NewReader(pr).ReadString('\n')
	require.NoError(t, err)
	url = strings.TrimSpace(url)
	page := get(t, ctx, url)
	elsewhere := get(t, ctx, url+"nothing")
	cancel()

	// Assert
	assert.Regexp(t, `^http://127\.0\.0\.1:\d+/$`, url)
	assert.Equal(t, http.StatusOK, page.status)
	assert.Equal(t, "text/html; charset=utf-8", page.contentType)
	assert.Contains(t, page.body, `"kind":"Vocabulary"`)
	assert.Equal(t, http.StatusNotFound, elsewhere.status)
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop when the context was cancelled")
	}
	_, err = fetch(t.Context(), url)
	assert.Error(t, err)
}

func TestServeErrors(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		out     func(t *testing.T) io.Writer
		wantErr string
	}{
		{name: "an address that cannot be listened on", addr: "256.0.0.1:0", wantErr: "listen on 256.0.0.1:0"},
		{
			name: "the address cannot be printed", addr: "127.0.0.1:0",
			out: func(t *testing.T) io.Writer {
				w, _ := newWriter(t, errWrite)
				return w
			},
			wantErr: "print address: broken pipe",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			out := io.Discard
			if tt.out != nil {
				out = tt.out(t)
			}

			// Act
			err := serve(t.Context(), out, tt.addr, []byte("page"))

			// Assert
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

type response struct {
	status      int
	contentType string
	body        string
}

func get(t *testing.T, ctx context.Context, url string) response {
	t.Helper()
	res, err := fetch(ctx, url)
	require.NoError(t, err)
	return res
}

func fetch(ctx context.Context, url string) (response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return response{}, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return response{}, err
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	return response{status: res.StatusCode, contentType: res.Header.Get("Content-Type"), body: string(body)}, err
}
