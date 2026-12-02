package usecase

import (
	"errors"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// As appusecase.InvalidRequest, with the validation that refused the request; nil leaves Validation unset.
func invalidRequest(reason string, detail []appusecase.FieldError, validation *ValidateResult) *appusecase.Error {
	e := appusecase.InvalidRequest(reason, detail)
	if validation != nil {
		e.Validation = validation
	}
	return e
}

func executionErrorOf(id string, err error) error {
	switch {
	case errors.Is(err, service.ErrExecutionNotFound):
		return appusecase.NotFound("execution", id)
	case errors.Is(err, service.ErrExecutionAlreadyFinished):
		return appusecase.Conflict(appusecase.CodeAlreadyFinished, "the execution has finished")
	case errors.Is(err, service.ErrExecutionNotFinished):
		return appusecase.Conflict(appusecase.CodeNotFinished, "the execution has not finished")
	case errors.Is(err, service.ErrShuttingDown):
		return &appusecase.Error{Kind: appusecase.ErrorKindUnavailable, Code: appusecase.CodeShuttingDown, Reason: "the server is shutting down"}
	}
	return err
}

func conflictDetails(conflicts []error) []appusecase.FieldError {
	details := make([]appusecase.FieldError, 0, len(conflicts))
	for _, err := range conflicts {
		details = append(details, conflictDetail(err))
	}
	return details
}

func conflictDetail(err error) appusecase.FieldError {
	if errors.Is(err, service.ErrNameTaken) {
		return appusecase.FieldError{Field: "name", Code: appusecase.CodeExecutionNameTaken, Reason: "used by a live execution"}
	}
	return appusecase.FieldError{Field: "name", Code: appusecase.CodeInvalidRequest, Reason: err.Error()}
}
