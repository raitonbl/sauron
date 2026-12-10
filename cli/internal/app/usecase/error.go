package usecase

import (
	"slices"
	"strings"
)

type ErrorKind int

const (
	ErrorKindInvalid ErrorKind = iota + 1
	ErrorKindNotFound
	ErrorKindConflict
	ErrorKindUnavailable
	ErrorKindTooLarge
)

// A refusal a caller can act on; its JSON is the API's error body. Validation is the validation result that refused
// the request, nil when none did.
type Error struct {
	Kind    ErrorKind `json:"-"`
	Code    string    `json:"code"`
	Reason  string    `json:"reason"`
	Message string    `json:"message,omitempty"`
	// What made git fail, with CodeGitFailed only: AUTH, NOT_FOUND, NETWORK, REF or OTHER.
	FailureCause string       `json:"cause,omitempty"`
	Detail       []FieldError `json:"detail,omitempty"`
	Validation   any          `json:"validation,omitempty"`
	cause        error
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

// Returns a copy with Message and each detail's reason masked; e is left as is, and Reason is fixed text.
func (e *Error) Masked(mask func(string) string) *Error {
	masked := *e
	masked.Message = mask(e.Message)
	masked.Detail = slices.Clone(e.Detail)
	for i := range masked.Detail {
		masked.Detail[i].Reason = mask(masked.Detail[i].Reason)
	}
	return &masked
}

func NotFound(what, id string) *Error {
	return &Error{Kind: ErrorKindNotFound, Code: CodeNotFound, Reason: "no such " + what, Message: what + " " + id + " does not exist"}
}

func Conflict(code, reason string) *Error {
	return &Error{Kind: ErrorKindConflict, Code: code, Reason: reason}
}

func TooLarge(code, reason string) *Error {
	return &Error{Kind: ErrorKindTooLarge, Code: code, Reason: reason}
}

func ShuttingDown() *Error {
	return &Error{Kind: ErrorKindUnavailable, Code: CodeShuttingDown, Reason: "the server is shutting down"}
}

// A clone fetched again since the commit the request read.
func CommitChanged() *Error {
	return Conflict(CodeCommitChanged, "the project was fetched again: fetch it again")
}

func Invalid(code, reason string, cause error) *Error {
	e := &Error{Kind: ErrorKindInvalid, Code: code, Reason: reason, cause: cause}
	if cause != nil {
		e.Message = cause.Error()
	}
	return e
}

// A conflict only when every detail is a conflict with live state (a *_NAME_TAKEN code); any other problem makes the
// whole request invalid.
func InvalidRequest(reason string, detail []FieldError) *Error {
	e := &Error{Kind: ErrorKindConflict, Reason: reason, Detail: detail}
	parts := make([]string, 0, len(detail))
	for _, d := range detail {
		parts = append(parts, d.Field+": "+d.Reason)
		if !strings.HasSuffix(d.Code, "_NAME_TAKEN") {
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
