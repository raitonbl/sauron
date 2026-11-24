package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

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

// TestNewVocabularyCmd drives the command from its flags to its output, through the
// real graph on the operating system's filesystem.
func TestNewVocabularyCmd(t *testing.T) {
	cfg := writeConfig(t, specTwoEngines)
	dir := filepath.Dir(cfg)
	file := func(name string) string { return filepath.Join(dir, name) }
	tests := []struct {
		name       string
		args       []string
		wantOut    func(t *testing.T, out string)
		wantFile   string
		wantInFile func(t *testing.T, content string)
		wantMsg    string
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
		{name: "no engine is an error", args: []string{"--format", "json"}, wantMsg: "the vocabulary depends on the engine; set --engine"},
		{name: "an unknown format is an error", args: []string{"--config", cfg, "--format", "xml"}, wantMsg: `unknown format "xml": use html, json or yaml`},
		{name: "two files are too many", args: []string{"--config", cfg, "a", "b"}, wantMsg: "accepts at most 1 arg(s)"},
		{name: "--parameter is unknown", args: []string{"--parameter", "a=b"}, wantMsg: "unknown flag: --parameter"},
		{name: "--repository-url is unknown", args: []string{"--repository-url", "u"}, wantMsg: "unknown flag: --repository-url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c := NewVocabularyCmd(build)

			// Act
			out, err := execute(t, c, tt.args...)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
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
		wantErr  error
		wantMsg  string
	}{
		{name: "json goes to the output", output: vocabularyOutput{format: formatJSON}, want: []string{`"apiVersion": "sauron.delfimarime.github.io/v1alpha1"`, `"text": "a <branch>"`}},
		{name: "yaml goes to the output", output: vocabularyOutput{format: formatYAML}, want: []string{"apiVersion: sauron.delfimarime.github.io/v1alpha1\n", "  engine: ci\n"}},
		{name: "the output cannot be written", output: vocabularyOutput{format: formatJSON}, writeErr: errWrite, wantErr: errWrite, wantMsg: "print vocabulary"},
		{name: "an unknown format", output: vocabularyOutput{format: "xml"}, wantMsg: `unknown format "xml"`},
		{name: "use case error", output: vocabularyOutput{format: formatJSON}, ucErr: errBoom, wantErr: errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			uc := newVocabularyUseCase(tt.ucErr)
			out, written := newWriter(t, tt.writeErr)

			// Act
			err := vocabularyWith(t.Context(), out, uc, tt.output)

			// Assert
			switch {
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, tt.wantMsg)
			case tt.wantMsg != "":
				assert.ErrorContains(t, err, tt.wantMsg)
			default:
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
		want    string
		wantErr error
	}{
		{name: "yaml takes the place of the output", output: vocabularyOutput{format: formatYAML, file: "v.yaml"}, want: "kind: Vocabulary\n"},
		{name: "html writes the page", output: vocabularyOutput{format: formatHTML, file: "v.html"}, want: "<!doctype html>"},
		{name: "the file cannot be written", output: vocabularyOutput{format: formatJSON, file: "a-file/v.json"}, wantErr: syscall.ENOTDIR},
		{name: "a missing folder is not created", output: vocabularyOutput{format: formatYAML, file: "out/v.yaml"}, wantErr: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(dir, "a-file"), nil, 0o600))
			output := tt.output
			output.file = filepath.Join(dir, filepath.FromSlash(output.file))
			out, written := newWriter(t, nil)

			// Act
			err := vocabularyWith(t.Context(), out, newVocabularyUseCase(nil), output)

			// Assert
			assert.Empty(t, written.String())
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.ErrorContains(t, err, "write "+output.file)
				return
			}
			require.NoError(t, err)
			content, err := os.ReadFile(output.file)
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
		done <- vocabularyWith(ctx, pw, uc, vocabularyOutput{format: formatHTML, addr: "127.0.0.1:0"})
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
	assert.ErrorIs(t, err, syscall.ECONNREFUSED, "the server is down")
}

func TestServeErrors(t *testing.T) {
	tests := []struct {
		name    string
		addr    string
		out     func(t *testing.T) io.Writer
		wantErr error
		wantMsg string
	}{
		{name: "an address that cannot be listened on", addr: "256.0.0.1:0", wantMsg: "listen on 256.0.0.1:0"},
		{
			name: "the address cannot be printed", addr: "127.0.0.1:0",
			out: func(t *testing.T) io.Writer {
				w, _ := newWriter(t, errWrite)
				return w
			},
			wantErr: errWrite,
			wantMsg: "print address",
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
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.ErrorContains(t, err, tt.wantMsg)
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
