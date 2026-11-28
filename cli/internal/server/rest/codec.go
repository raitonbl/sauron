package rest

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

const (
	maxBodyBytes = 1 << 20
	reasonBody   = "the body is not valid JSON for this request"
)

// marshalOptions writes invalid UTF-8, such as engine output in Latin-1, as U+FFFD, as v1 did.
func marshalOptions() json.Options {
	return json.JoinOptions(json.Deterministic(true), jsontext.AllowInvalidUTF8(true))
}

func unmarshalOptions() json.Options {
	return json.RejectUnknownMembers(true)
}

const contentTypeJSON = "application/json"

// encode runs before a responder sets a header or the status, so that a marshal error is Abort's 500.
func encode(data any) ([]byte, error) {
	body, err := json.Marshal(data, marshalOptions())
	if err != nil {
		return nil, fmt.Errorf("rest: encode: %w", err)
	}
	return body, nil
}

// newValidator names a field by its json tag, else its form tag, so that a detail names
// what the client sent.
func newValidator() *validator.Validate {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.SetTagName("binding")
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		for _, tag := range []string{"json", "form"} {
			name, _, _ := strings.Cut(f.Tag.Get(tag), ",")
			if name != "" && name != "-" {
				return name
			}
		}
		return f.Name
	})
	return v
}

type jsonBinding struct{ validate *validator.Validate }

func (b jsonBinding) Bind(req *http.Request, obj any) error {
	if err := decodeJSON(req, obj); err != nil {
		return err
	}
	return bindError(b.validate.Struct(obj))
}

// decodeJSON is Bind without the validator, for a body no struct describes.
func decodeJSON(req *http.Request, obj any) error {
	if req == nil || req.Body == nil {
		return invalidBody(reasonBody, "the body is empty")
	}
	if err := json.UnmarshalRead(http.MaxBytesReader(nil, req.Body, maxBodyBytes), obj, unmarshalOptions()); err != nil {
		return decodeError(err)
	}
	return nil
}

type queryBinding struct{ validate *validator.Validate }

func (b queryBinding) Bind(req *http.Request, obj any) error {
	if err := binding.MapFormWithTag(obj, req.URL.Query(), "form"); err != nil {
		return &usecase.Error{Kind: usecase.ErrorKindInvalid, Code: usecase.CodeInvalidRequest, Reason: "the query is invalid", Message: err.Error()}
	}
	return bindError(b.validate.Struct(obj))
}

// decodeError names the JSON member and the problem, never the decoder's text, which holds Go type names.
func decodeError(err error) error {
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return invalidBody("the body is larger than 1 MiB", "the body is larger than 1 MiB")
	}
	return invalidBody(reasonBody, bodyProblem(err))
}

func bodyProblem(err error) string {
	if se, ok := errors.AsType[*json.SemanticError](err); ok {
		if errors.Is(se.Err, json.ErrUnknownName) {
			return memberOf(se.JSONPointer) + " is unknown"
		}
		return memberOf(se.JSONPointer) + " has the wrong type"
	}
	if sy, ok := errors.AsType[*jsontext.SyntacticError](err); ok && errors.Is(sy.Err, jsontext.ErrDuplicateName) {
		return memberOf(sy.JSONPointer) + " appears more than once"
	}
	return "the body is not well-formed JSON"
}

// memberOf writes a JSON Pointer as a dotted path; the root is the body.
func memberOf(p jsontext.Pointer) string {
	if p == "" {
		return "the body"
	}
	return `the member "` + strings.Join(slices.Collect(p.Tokens()), ".") + `"`
}

// bindError turns the validator's field errors, in field order, into one INVALID_REQUEST.
// Any other validator error is a request struct the validator cannot read: a bug, not the client's.
func bindError(err error) error {
	if err == nil {
		return nil
	}
	fields, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok {
		return fmt.Errorf("rest: validate: %w", err)
	}
	const reason = "the request is invalid"
	detail := make([]usecase.FieldError, 0, len(fields))
	parts := make([]string, 0, len(fields))
	for _, fe := range fields {
		d := usecase.FieldError{Field: fe.Field(), Code: usecase.CodeInvalidRequest, Reason: reasonOf(fe)}
		detail = append(detail, d)
		parts = append(parts, d.Field+": "+d.Reason)
	}
	return &usecase.Error{
		Kind:    usecase.ErrorKindInvalid,
		Code:    usecase.CodeInvalidRequest,
		Reason:  reason,
		Message: reason + ": " + strings.Join(parts, "; "),
		Detail:  detail,
	}
}

func reasonOf(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "number":
		return "must be a whole number"
	case "min", "gte":
		return "must be at least " + fe.Param()
	case "max", "lte":
		if fe.Kind() == reflect.String {
			return "is too long"
		}
		return "must be at most " + fe.Param()
	case "startsnotwith":
		// Paging's only use: a number led by 0 is 0 or written with a leading zero.
		return "must be at least 1"
	default:
		return "is invalid"
	}
}
