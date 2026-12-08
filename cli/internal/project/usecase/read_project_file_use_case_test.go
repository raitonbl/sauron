package usecase

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	execservice "github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/service"
	servicemock "github.com/raitonbl/sauron/cli/internal/project/service/mock"
)

func TestReadProjectFileUseCase(t *testing.T) {
	boom := errors.New("boom")
	notReadable := []appusecase.FieldError{{Field: "path", Code: appusecase.CodeInvalidRequest, Reason: "not the path of a .feature file directly inside the project or one folder down, nor of the index, the values file or a preset file directly inside it"}}
	tests := []struct {
		name       string
		path       string
		data       []byte
		err        error
		want       *ReadProjectFileResult
		wantKind   appusecase.ErrorKind
		wantCode   string
		wantDetail []appusecase.FieldError
		wantErr    error
		wantRead   bool
	}{
		{name: "a feature file, masked", path: "deploy.feature", data: []byte("Feature: Deploy with s3cr3t\n"), want: &ReadProjectFileResult{MaskedText: "Feature: Deploy with ***\n"}, wantRead: true},
		{name: "a hidden feature file, which a run reads", path: ".hidden.feature", data: []byte("Feature: H\n"), want: &ReadProjectFileResult{MaskedText: "Feature: H\n"}, wantRead: true},
		{name: "index.yaml", path: "index.yaml", data: []byte("a: s3cr3t"), want: &ReadProjectFileResult{MaskedText: "a: ***"}, wantRead: true},
		{name: "index.json", path: "index.json", data: []byte("{}"), want: &ReadProjectFileResult{MaskedText: "{}"}, wantRead: true},
		{name: "values.yaml", path: "values.yaml", data: []byte("a: b"), want: &ReadProjectFileResult{MaskedText: "a: b"}, wantRead: true},
		{name: "values.json", path: "values.json", data: []byte("{}"), want: &ReadProjectFileResult{MaskedText: "{}"}, wantRead: true},
		{name: "a preset file, masked", path: "dev.preset.yaml", data: []byte("token: s3cr3t"), want: &ReadProjectFileResult{MaskedText: "token: ***"}, wantRead: true},
		{name: "a preset file in a folder", path: "sub/x.preset.yaml", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "the old parameters file", path: "parameters.yaml", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "another file", path: "notes.txt", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "a feature file one folder down, which a run reads", path: "nested/smoke.feature", data: []byte("Feature: N\n"), want: &ReadProjectFileResult{MaskedText: "Feature: N\n"}, wantRead: true},
		{name: "a feature file two folders down, which a run does not read", path: "a/b/smoke.feature", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "an index in a folder", path: "nested/index.yaml", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "a feature file in a hidden folder", path: ".git/smoke.feature", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "a path out of the project", path: "../other/x.feature", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "an absolute path", path: "/etc/x.feature", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "no path", path: "", wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest, wantDetail: notReadable},
		{name: "a missing file", path: "missing.feature", err: fs.ErrNotExist, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound, wantRead: true},
		{name: "over 1 MiB", path: "large.feature", err: service.ErrFileTooLarge, wantKind: appusecase.ErrorKindTooLarge, wantCode: appusecase.CodeFileTooLarge, wantRead: true},
		{
			name: "a link out of the project", path: "escape.feature", err: service.ErrFileUnreadable, wantRead: true,
			wantKind: appusecase.ErrorKindInvalid, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{{Field: "path", Code: appusecase.CodeInvalidRequest, Reason: "cannot be opened inside the project"}},
		},
		{name: "an unknown project", path: "a.feature", err: execservice.ErrProjectNotFound, wantKind: appusecase.ErrorKindNotFound, wantCode: appusecase.CodeNotFound, wantRead: true},
		{name: "a clone that moved", path: "a.feature", err: execservice.ErrCommitChanged, wantKind: appusecase.ErrorKindConflict, wantCode: appusecase.CodeCommitChanged, wantRead: true},
		{name: "any other failure", path: "a.feature", err: boom, wantErr: boom, wantRead: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			projects := &servicemock.MockBasedProjectService{}
			if tt.wantRead {
				projects.On("ReadFile", t.Context(), "alpha", "abc123", tt.path).Return(tt.data, tt.err)
			}
			mask := &config.SecretMask{}
			mask.Add("s3cr3t")
			uc := newReadProjectFileUseCase(projects, mask)

			// Act
			got, err := uc.Execute(t.Context(), ReadProjectFileRequest{Project: "alpha", Commit: "abc123", Path: tt.path})

			// Assert
			assert.Equal(t, tt.want, got)
			switch {
			case tt.wantKind != 0:
				refused := requireRefusal(t, err, tt.wantKind)
				assert.Equal(t, tt.wantCode, refused.Code)
				assert.Equal(t, tt.wantDetail, refused.Detail)
			case tt.wantErr != nil:
				assert.ErrorIs(t, err, tt.wantErr)
			default:
				require.NoError(t, err)
			}
			projects.AssertExpectations(t)
		})
	}
}
