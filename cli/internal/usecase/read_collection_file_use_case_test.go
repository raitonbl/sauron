package usecase

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

func TestReadCollectionFileUseCase(t *testing.T) {
	notAFeature := []FieldError{{Field: "path", Code: CodeInvalidRequest, Reason: "not the path of a .feature file or of the parameters file inside the collection"}}
	notOpened := []FieldError{{Field: "path", Code: CodeInvalidRequest, Reason: "cannot be opened inside the collection"}}
	tests := []struct {
		name       string
		req        ReadCollectionFileRequest
		want       *ReadCollectionFileResult
		wantKind   ErrorKind
		wantCode   string
		wantDetail []FieldError
	}{
		{
			name: "a feature file, masked",
			req:  ReadCollectionFileRequest{Collection: "features", Path: "deploy.feature"},
			want: &ReadCollectionFileResult{Text: "Feature: Deploy with ***\n"},
		},
		{name: "a feature file in a folder, which a run does not read", req: ReadCollectionFileRequest{Collection: "features", Path: "nested/smoke.feature"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "a hidden feature file, which a run reads", req: ReadCollectionFileRequest{Collection: "features", Path: ".hidden.feature"}, want: &ReadCollectionFileResult{Text: "Feature: Hidden\n"}},
		{name: "the parameters file, masked", req: ReadCollectionFileRequest{Collection: "features", Path: "parameters.yaml"}, want: &ReadCollectionFileResult{Text: "kind: Parameters # ***\n"}},
		{name: "another YAML file", req: ReadCollectionFileRequest{Collection: "features", Path: "values.yaml"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "1 MiB", req: ReadCollectionFileRequest{Collection: "features", Path: "limit.feature"}, want: &ReadCollectionFileResult{Text: strings.Repeat("a", 1<<20)}},
		{name: "over 1 MiB", req: ReadCollectionFileRequest{Collection: "features", Path: "large.feature"}, wantKind: ErrorKindTooLarge, wantCode: CodeFileTooLarge},
		{name: "not a feature file", req: ReadCollectionFileRequest{Collection: "features", Path: "notes.txt"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "a path out of the collection", req: ReadCollectionFileRequest{Collection: "features", Path: "../other/x.feature"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "a path that comes back in", req: ReadCollectionFileRequest{Collection: "features", Path: "nested/../../features/deploy.feature"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "an absolute path", req: ReadCollectionFileRequest{Collection: "features", Path: "/etc/x.feature"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notAFeature},
		{name: "a symlink out of the collection", req: ReadCollectionFileRequest{Collection: "features", Path: "escape.feature"}, wantKind: ErrorKindInvalid, wantCode: CodeInvalidRequest, wantDetail: notOpened},
		{name: "a missing file", req: ReadCollectionFileRequest{Collection: "features", Path: "missing.feature"}, wantKind: ErrorKindNotFound, wantCode: CodeNotFound},
		{name: "a directory", req: ReadCollectionFileRequest{Collection: "features", Path: "folder.feature"}, wantKind: ErrorKindNotFound, wantCode: CodeNotFound},
		{name: "an unknown collection", req: ReadCollectionFileRequest{Collection: "missing", Path: "deploy.feature"}, wantKind: ErrorKindNotFound, wantCode: CodeNotFound},
		{name: "a collection that is a path", req: ReadCollectionFileRequest{Collection: "..", Path: "deploy.feature"}, wantKind: ErrorKindNotFound, wantCode: CodeNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"features/deploy.feature":       "Feature: Deploy with s3cr3t\n",
				"features/nested/smoke.feature": "Feature: Smoke\n",
				"features/.hidden.feature":      "Feature: Hidden\n",
				"features/limit.feature":        strings.Repeat("a", 1<<20),
				"features/large.feature":        strings.Repeat("a", 1<<20+1),
				"features/notes.txt":            "notes",
				"features/parameters.yaml":      "kind: Parameters # s3cr3t\n",
				"features/values.yaml":          "a: b\n",
				"other/x.feature":               "Feature: Other\n",
			})
			require.NoError(t, os.Mkdir(filepath.Join(dir, "features", "folder.feature"), 0o750))
			require.NoError(t, os.Symlink(filepath.Join(dir, "other", "x.feature"), filepath.Join(dir, "features", "escape.feature")))
			mask := &config.SecretMask{}
			mask.Add("s3cr3t")
			uc := newReadCollectionFileUseCase(mask, config.Configuration{Web: config.Web{WorkDirectory: dir}})

			// Act
			got, err := uc.Execute(t.Context(), tt.req)

			// Assert
			assert.Equal(t, tt.want, got)
			if tt.wantKind != 0 {
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, refused.Code)
				assert.Equal(t, tt.wantDetail, refused.Detail)
				return
			}
			require.NoError(t, err)
		})
	}
}
