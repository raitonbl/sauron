package client

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

var errNotSauron = errors.New("what answers is not Sauron")

// No Sauron answers at Server. Its message names the way out.
type UnreachableError struct {
	Server string
	Err    error
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("cannot reach Sauron at %s (%s).\nStart it with \"sauron serve\", or point at another one with --server.", e.Server, cause(e.Err))
}

func (e *UnreachableError) Unwrap() error { return e.Err }

// A refusal of the web API: its status and the body every refusal carries (the Error schema).
type APIError struct {
	Status  int
	Code    string       `json:"code"`
	Reason  string       `json:"reason"`
	Message string       `json:"message,omitempty"`
	Detail  []FieldError `json:"detail,omitempty"`
}

// One member or parameter at fault.
type FieldError struct {
	Field  string `json:"field"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

func (e *APIError) Error() string {
	var b strings.Builder
	b.WriteString(e.Reason)
	if e.Message != "" {
		b.WriteString(": " + e.Message)
	}
	for _, d := range e.Detail {
		b.WriteString("\n  " + d.Field + ": " + d.Reason)
	}
	return b.String()
}

// True for a refusal the server makes because what the request names does not exist.
func (e *APIError) NotFound() bool {
	return e.Status == http.StatusNotFound
}

// A body that is not the Error schema keeps its status as the reason.
func newAPIError(status int, body []byte) *APIError {
	e := &APIError{Status: status}
	if err := json.Unmarshal(body, e); err != nil || e.Reason == "" {
		e.Reason = fmt.Sprintf("the server answered %d %s", status, http.StatusText(status))
	}
	e.Status = status
	return e
}

// The innermost error's text, which names what refused the connection.
func cause(err error) string {
	for {
		next := errors.Unwrap(err)
		if next == nil {
			return err.Error()
		}
		err = next
	}
}
