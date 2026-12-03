package rest

import (
	jsonv1 "encoding/json"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	consoleusecase "github.com/raitonbl/sauron/cli/internal/console/usecase"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func TestEncode(t *testing.T) {
	tests := []struct {
		name    string
		data    any
		want    string
		wantErr bool
	}{
		{name: "map keys sorted", data: map[string]string{"c": "3", "a": "1", "b": "2"}, want: `{"a":"1","b":"2","c":"3"}`},
		{name: "nil slice is []", data: []string(nil), want: `[]`},
		{name: "HTML characters written as is", data: "a<b&c", want: `"a<b&c"`},
		{name: "invalid UTF-8 is U+FFFD", data: executionusecase.LogEntry{Message: "caf\xe9"}, want: `{"message":"caf\ufffd"}`},
		{name: "a value JSON cannot hold", data: make(chan int), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := encode(tt.data)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			assert.JSONEq(t, tt.want, string(got))
		})
	}
}

func TestJSONv2KeepsTheV1Shape(t *testing.T) {
	tests := []struct {
		name  string
		value any
	}{
		{name: "validation problem at line 0", value: executionusecase.ValidateResult{State: "INVALID", Feature: []executionusecase.ValidateFeature{{Path: "a.feature", Problem: []executionusecase.ValidateProblem{{Type: "T", Reason: "r"}}}}}},
		{name: "trace with zero durations and status", value: executionusecase.Trace{Step: []executionusecase.TraceStep{{Request: []executionusecase.TraceHTTPRequest{{}}}}, Request: []executionusecase.TraceHTTPRequest{{}}}},
		{name: "entry with a key only", value: appusecase.SettingEntry{Key: "k"}},
		{name: "sensitive entry", value: appusecase.SettingEntry{Key: "t", Value: "s", Sensitive: true}},
		{name: "execution, with the empty tags and scenarios it always has", value: executionusecase.Execution{Tags: []string{}, Scenario: []string{}}},
		{name: "scenario with an empty engine", value: executionusecase.Scenario{Engine: &executionusecase.Engine{}}},
		{name: "log entry", value: executionusecase.LogEntry{}},
		{name: "info", value: consoleusecase.Info{}},
		{name: "plugin", value: executionusecase.Plugin{ID: "p"}},
		{name: "error", value: appusecase.Error{Code: "X"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			want, err := jsonv1.Marshal(tt.value)
			require.NoError(t, err)

			// Act
			got, err := json.Marshal(tt.value, marshalOptions())

			// Assert
			require.NoError(t, err)
			assert.JSONEq(t, string(want), string(got))
		})
	}
}

type bindTarget struct {
	Name string `json:"name" binding:"max=3"`
	N    string `json:"n"    binding:"omitempty,number"`
}

func TestJSONBinding(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		want       bindTarget
		wantCode   string
		wantDetail []appusecase.FieldError
	}{
		{name: "valid", body: `{"name":"a","n":"2"}`, want: bindTarget{Name: "a", N: "2"}},
		{name: "a wrong type", body: `{"name":1}`, wantCode: codeInvalidBody},
		{name: "an unknown member", body: `{"name":"a","x":1}`, wantCode: codeInvalidBody},
		{name: "a member in the wrong case", body: `{"Name":"a"}`, wantCode: codeInvalidBody},
		{name: "a duplicate member", body: `{"name":"a","name":"b"}`, wantCode: codeInvalidBody},
		{name: "two values", body: `{"name":"a"} {}`, wantCode: codeInvalidBody},
		{name: "an empty body", body: ``, wantCode: codeInvalidBody},
		{name: "over 1 MiB", body: `{"name":"` + strings.Repeat("a", maxBodyBytes) + `"}`, wantCode: codeInvalidBody},
		{name: "invalid UTF-8", body: "{\"name\":\"\xff\"}", wantCode: codeInvalidBody},
		{
			name: "shape rules, all at once", body: `{"name":"abcd","n":"-1"}`, wantCode: appusecase.CodeInvalidRequest,
			wantDetail: []appusecase.FieldError{
				{Field: "name", Code: appusecase.CodeInvalidRequest, Reason: "is too long"},
				{Field: "n", Code: appusecase.CodeInvalidRequest, Reason: "must be a whole number"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			var got bindTarget

			// Act
			err := jsonBinding{newValidator()}.Bind(req, &got)

			// Assert
			if tt.wantCode != "" {
				e := requireUsecaseError(t, err)
				assert.Equal(t, tt.wantCode, e.Code)
				assert.Equal(t, tt.wantDetail, e.Detail)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestDecodeError(t *testing.T) {
	type nested struct {
		C int `json:"c"`
	}
	type target struct {
		A string `json:"a"`
		B nested `json:"b"`
		L []int  `json:"l"`
	}
	tests := []struct {
		name        string
		body        string
		wantMessage string
	}{
		{name: "a wrong type", body: `{"a":1}`, wantMessage: `the member "a" has the wrong type`},
		{name: "a wrong type in an object", body: `{"b":{"c":"s"}}`, wantMessage: `the member "b.c" has the wrong type`},
		{name: "a wrong type in an array", body: `{"l":[1,"x"]}`, wantMessage: `the member "l.1" has the wrong type`},
		{name: "a fraction for a whole number", body: `{"b":{"c":1.5}}`, wantMessage: `the member "b.c" has the wrong type`},
		{name: "the body is the wrong type", body: `[]`, wantMessage: "the body has the wrong type"},
		{name: "an unknown member", body: `{"x":1}`, wantMessage: `the member "x" is unknown`},
		{name: "an unknown nested member", body: `{"b":{"z":1}}`, wantMessage: `the member "b.z" is unknown`},
		{name: "a duplicate member", body: `{"a":"1","a":"2"}`, wantMessage: `the member "a" appears more than once`},
		{name: "a duplicate nested member", body: `{"b":{"c":1,"c":2}}`, wantMessage: `the member "b.c" appears more than once`},
		{name: "a truncated body", body: `{"a":`, wantMessage: "the body is not well-formed JSON"},
		{name: "an empty body", body: ``, wantMessage: "the body is not well-formed JSON"},
		{name: "two values", body: `{} {}`, wantMessage: "the body is not well-formed JSON"},
		{name: "invalid UTF-8", body: "{\"a\":\"\xff\"}", wantMessage: "the body is not well-formed JSON"},
		{name: "over 1 MiB", body: `{"a":"` + strings.Repeat("a", maxBodyBytes) + `"}`, wantMessage: "the body is larger than 1 MiB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(tt.body))
			var got target

			// Act
			err := decodeJSON(req, &got)

			// Assert
			e := requireUsecaseError(t, err)
			assert.Equal(t, codeInvalidBody, e.Code)
			assert.Equal(t, appusecase.ErrorKindInvalid, e.Kind)
			assert.Equal(t, tt.wantMessage, e.Message)
			assert.Nil(t, e.Detail)
			assert.NotContains(t, e.Message, "Go ")
			assert.NotContains(t, e.Message, "json:")
			assert.NotContains(t, e.Message, "jsontext")
		})
	}
}

func TestDecodeJSONWithoutABody(t *testing.T) {
	tests := []struct {
		name string
		req  *http.Request
	}{
		{name: "a nil request", req: nil},
		{name: "a nil body", req: &http.Request{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			err := decodeJSON(tt.req, &bindTarget{})

			// Assert
			e := requireUsecaseError(t, err)
			assert.Equal(t, codeInvalidBody, e.Code)
			assert.Equal(t, "the body is empty", e.Message)
		})
	}
}

func TestBindingErrorNamesTheJSONField(t *testing.T) {
	type target struct {
		MaximumConcurrency int    `json:"maximumConcurrency" binding:"min=0"`
		FeatureID          string `form:"featureId"          binding:"required"`
	}
	tests := []struct {
		name string
		obj  target
		want []string
	}{
		{name: "json and form names", obj: target{MaximumConcurrency: -1}, want: []string{"maximumConcurrency", "featureId"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			v := newValidator()

			// Act
			err := bindError(v.Struct(tt.obj))

			// Assert
			e := requireUsecaseError(t, err)
			got := make([]string, 0, len(e.Detail))
			for _, d := range e.Detail {
				got = append(got, d.Field)
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestQueryBinding(t *testing.T) {
	type target struct {
		State string `form:"state"`
		Count int    `form:"count" binding:"min=0"`
	}
	tests := []struct {
		name     string
		query    string
		want     target
		wantCode string
	}{
		{name: "values filled", query: "state=RUNNING&count=3", want: target{State: "RUNNING", Count: 3}},
		{name: "an absent parameter is the zero value", query: "state=RUNNING", want: target{State: "RUNNING"}},
		{name: "an unknown parameter is ignored", query: "x=1&count=2", want: target{Count: 2}},
		{name: "a value that is not a number", query: "count=x", wantCode: appusecase.CodeInvalidRequest},
		{name: "a tag broken", query: "count=-1", wantCode: appusecase.CodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+tt.query, nil)
			var got target

			// Act
			err := queryBinding{newValidator()}.Bind(req, &got)

			// Assert
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, requireUsecaseError(t, err).Code)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func requireUsecaseError(t *testing.T, err error) *appusecase.Error {
	t.Helper()
	e, ok := errors.AsType[*appusecase.Error](err)
	require.True(t, ok, "want *appusecase.Error, got %T: %v", err, err)
	assert.Equal(t, appusecase.ErrorKindInvalid, e.Kind)
	return e
}
