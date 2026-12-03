package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func validationRouteCases(t *testing.T) []routeCase {
	t.Helper()
	validationOK := sample[executionusecase.ValidateResult](t, "validation-ok.json")
	validationInvalid := sample[executionusecase.ValidateResult](t, "validation-invalid.json")
	invalid := func(code string) error { return sampleError(t, code, appusecase.ErrorKindInvalid) }
	body := string(goldenFile(t, validationBodyFixture))
	request := executionusecase.ValidateRequest{
		Project: "features", Commit: "0123abcdef0123abcdef0123abcdef0123abcdef", Scenario: []string{"deploy.feature", "approvals.feature:Manual approvals"},
	}
	return []routeCase{
		{
			name: "validation, a valid project", method: http.MethodPost, target: BasePath + "/validation", body: body,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, request).Return(&validationOK, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-ok.json"),
		},
		{
			name: "validation, an invalid project", method: http.MethodPost, target: BasePath + "/validation", body: body,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, request).Return(&validationInvalid, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-invalid.json"),
		},
		{
			name: "validation, a clone that moved", method: http.MethodPost, target: BasePath + "/validation", body: body,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, request).Return(nil, sampleError(t, appusecase.CodeCommitChanged, appusecase.ErrorKindConflict)).Once()
			},
			wantStatus: http.StatusConflict, assertBody: goldenBody("error/COMMIT_CHANGED.json"),
		},
		{
			name: "validation, no project", method: http.MethodPost, target: BasePath + "/validation", body: `{}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, executionusecase.ValidateRequest{}).
					Return(nil, appusecase.InvalidRequest("refused", []appusecase.FieldError{requiredField("project")})).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(requiredField("project")),
		},
		{
			name: "validation, a project that cannot be read", method: http.MethodPost, target: BasePath + "/validation", body: `{"project":"featurs"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, executionusecase.ValidateRequest{Project: "featurs"}).
					Return(nil, invalid(appusecase.CodePathNotFound)).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/PATH_NOT_FOUND.json"),
		},
	}
}

func TestValidationController(t *testing.T) {
	runRoutes(t, validationRouteCases(t))
}
