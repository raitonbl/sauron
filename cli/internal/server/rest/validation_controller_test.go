package rest

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func validationRouteCases(t *testing.T) []routeCase {
	t.Helper()
	validationOK := sample[usecase.ValidateResult](t, "validation-ok.json")
	validationInvalid := sample[usecase.ValidateResult](t, "validation-invalid.json")
	invalid := func(code string) error { return sampleError(t, code, usecase.ErrorKindInvalid) }
	return []routeCase{
		{
			name: "validation, a valid collection", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/features"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/features"}).Return(&validationOK, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-ok.json"),
		},
		{
			name: "validation, an invalid collection", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/features"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/features"}).Return(&validationInvalid, nil).Once()
			},
			wantStatus: http.StatusOK, assertBody: goldenBody("validation-invalid.json"),
		},
		{
			name: "validation, no path", method: http.MethodPost, target: BasePath + "/validation", body: `{}`,
			arrange:    func(*fixtureMocks) {},
			wantStatus: http.StatusBadRequest, assertBody: invalidRequest(requiredField("path")),
		},
		{
			name: "validation, unknown path", method: http.MethodPost, target: BasePath + "/validation", body: `{"path":"/home/dev/cli/featurs"}`,
			arrange: func(m *fixtureMocks) {
				m.Validate.On("Execute", mock.Anything, usecase.ValidateRequest{Path: "/home/dev/cli/featurs"}).
					Return(nil, invalid(usecase.CodePathNotFound)).Once()
			},
			wantStatus: http.StatusBadRequest, assertBody: goldenBody("error/PATH_NOT_FOUND.json"),
		},
	}
}

func TestValidationController(t *testing.T) {
	runRoutes(t, validationRouteCases(t))
}
