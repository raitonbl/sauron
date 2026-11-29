package usecase

import (
	"errors"
	"strings"

	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/fs/dir"
)

type ErrorKind int

const (
	ErrorKindInvalid ErrorKind = iota + 1
	ErrorKindNotFound
	ErrorKindConflict
	ErrorKindUnavailable
)

const (
	CodeInvalidRequest          = "INVALID_REQUEST"
	CodePathNotFound            = "PATH_NOT_FOUND"
	CodeInvalidCollection       = "INVALID_COLLECTION"
	CodeConcurrencyAboveLimit   = "CONCURRENCY_ABOVE_LIMIT"
	CodeInvalidParameterName    = "INVALID_PARAMETER_NAME"
	CodeInvalidStateTransition  = "INVALID_STATE_TRANSITION"
	CodeNotFound                = "NOT_FOUND"
	CodeExecutionNameTaken      = "EXECUTION_NAME_TAKEN"
	CodeReportDirectoryInUse    = "REPORT_DIRECTORY_IN_USE"
	CodeReportDirectoryNotEmpty = "REPORT_DIRECTORY_NOT_EMPTY"
	CodeNotFinished             = "NOT_FINISHED"
	CodeAlreadyFinished         = "ALREADY_FINISHED"
	CodeShuttingDown            = "SHUTTING_DOWN"
)

// Error is a refusal a caller can act on; its JSON is the API's error body.
type Error struct {
	Kind       ErrorKind       `json:"-"`
	Code       string          `json:"code"`
	Reason     string          `json:"reason"`
	Message    string          `json:"message,omitempty"`
	Detail     []FieldError    `json:"detail,omitempty"`
	Validation *ValidateResult `json:"validation,omitempty"`
	cause      error
}

type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func (e *Error) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return e.Reason
}

func (e *Error) Unwrap() error {
	return e.cause
}

func notFound(what, id string) *Error {
	return &Error{Kind: ErrorKindNotFound, Code: CodeNotFound, Reason: "no such " + what, Message: what + " " + id + " does not exist"}
}

func conflict(code, reason string) *Error {
	return &Error{Kind: ErrorKindConflict, Code: code, Reason: reason}
}

func invalid(code, reason string, cause error) *Error {
	e := &Error{Kind: ErrorKindInvalid, Code: code, Reason: reason, cause: cause}
	if cause != nil {
		e.Message = cause.Error()
	}
	return e
}

// invalidRequest is a 409 only when every detail is a conflict with live state; any other
// problem makes the whole request a 400.
func invalidRequest(reason string, detail []FieldError, validation *ValidateResult) *Error {
	e := &Error{Kind: ErrorKindConflict, Reason: reason, Detail: detail, Validation: validation}
	parts := make([]string, 0, len(detail))
	for _, d := range detail {
		parts = append(parts, d.Field+": "+d.Reason)
		if !isConflictCode(d.Code) {
			e.Kind = ErrorKindInvalid
		}
	}
	if e.Kind == ErrorKindInvalid || len(detail) == 0 {
		e.Kind, e.Code = ErrorKindInvalid, CodeInvalidRequest
	} else {
		e.Code = detail[0].Code
	}
	e.Message = reason
	if len(parts) > 0 {
		e.Message += ": " + strings.Join(parts, "; ")
	}
	return e
}

func isConflictCode(code string) bool {
	switch code {
	case CodeExecutionNameTaken, CodeReportDirectoryInUse, CodeReportDirectoryNotEmpty:
		return true
	}
	return false
}

// schedulerError maps an ExecutionService error about execution id; any other error is returned as it is.
func schedulerError(id string, err error) error {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return notFound("execution", id)
	case errors.Is(err, service.ErrAlreadyFinished):
		return conflict(CodeAlreadyFinished, "the execution has finished")
	case errors.Is(err, service.ErrNotFinished):
		return conflict(CodeNotFinished, "the execution has not finished")
	case errors.Is(err, service.ErrShuttingDown):
		return &Error{Kind: ErrorKindUnavailable, Code: CodeShuttingDown, Reason: "the server is shutting down"}
	}
	return err
}

// conflictDetails keeps the conflicts' order.
func conflictDetails(conflicts []error) []FieldError {
	details := make([]FieldError, 0, len(conflicts))
	for _, err := range conflicts {
		details = append(details, conflictDetail(err))
	}
	return details
}

func conflictDetail(err error) FieldError {
	const used = "used by a live execution"
	switch {
	case errors.Is(err, service.ErrNameTaken):
		return FieldError{Field: "name", Code: CodeExecutionNameTaken, Reason: used}
	case errors.Is(err, service.ErrReportDirectoryInUse):
		return FieldError{Field: "reportDirectory", Code: CodeReportDirectoryInUse, Reason: used}
	case errors.Is(err, dir.ErrNotEmpty):
		return FieldError{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not empty"}
	case errors.Is(err, dir.ErrNotDirectory):
		return FieldError{Field: "reportDirectory", Code: CodeReportDirectoryNotEmpty, Reason: "not a directory"}
	}
	return FieldError{Field: "reportDirectory", Code: CodeInvalidRequest, Reason: err.Error()}
}
