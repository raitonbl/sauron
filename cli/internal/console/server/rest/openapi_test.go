package rest

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	"github.com/pb33f/libopenapi-validator/config"
	liberrors "github.com/pb33f/libopenapi-validator/errors"
	"github.com/pb33f/libopenapi-validator/helpers"
	"github.com/pb33f/libopenapi-validator/schema_validation"
	"github.com/pb33f/libopenapi/datamodel"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const openAPIDir = "../../../../api/web/v1"

// The spec, with its relative reference to the vocabulary schema resolved from its own folder.
func loadOpenAPI(t *testing.T) (libopenapi.Document, *v3.Document) {
	t.Helper()
	spec, err := os.ReadFile(filepath.Join(openAPIDir, "openapi.yaml"))
	require.NoError(t, err)
	doc, err := libopenapi.NewDocumentWithConfiguration(spec, &datamodel.DocumentConfiguration{
		BasePath:            openAPIDir,
		SpecFilePath:        "openapi.yaml",
		AllowFileReferences: true,
	})
	require.NoError(t, err)
	model, err := doc.BuildV3Model()
	require.NoError(t, err)
	return doc, &model.Model
}

func validationProblems(errs []*liberrors.ValidationError) string {
	var b strings.Builder
	for _, e := range errs {
		fmt.Fprintf(&b, "%s: %s\n", e.Message, e.Reason)
		for _, s := range e.SchemaValidationErrors {
			fmt.Fprintf(&b, "  %s: %s\n", s.FieldPath, s.Reason)
		}
	}
	return b.String()
}

// Built once: every route case checks its response against it.
var routeValidator = sync.OnceValues(func() (validator.Validator, error) {
	spec, err := os.ReadFile(filepath.Join(openAPIDir, "openapi.yaml"))
	if err != nil {
		return nil, err
	}
	doc, err := libopenapi.NewDocumentWithConfiguration(spec, &datamodel.DocumentConfiguration{
		BasePath:            openAPIDir,
		SpecFilePath:        "openapi.yaml",
		AllowFileReferences: true,
	})
	if err != nil {
		return nil, err
	}
	v, errs := validator.NewValidator(doc, config.WithFormatAssertions())
	return v, errors.Join(errs...)
})

// The status and body a route answered with must be one its operation declares. A path the document
// or method the document does not have is left to TestOpenAPIDeclaresEveryRoute: only the API's NoRoute answers one.
func assertResponseFollowsOpenAPI(t *testing.T, req *http.Request, w *httptest.ResponseRecorder) {
	t.Helper()
	v, err := routeValidator()
	require.NoError(t, err)
	res := w.Result()
	defer func() { _ = res.Body.Close() }()
	ok, problems := v.ValidateHttpResponse(req, res)
	if !ok && slices.ContainsFunc(problems, func(e *liberrors.ValidationError) bool {
		return e.ValidationType == helpers.PathValidation &&
			(e.ValidationSubType == helpers.ValidationMissing || e.ValidationSubType == helpers.ValidationMissingOperation)
	}) {
		return
	}
	assert.True(t, ok, validationProblems(problems))
}

// Every route the controllers register is an operation of the document, and every operation is registered.
func TestOpenAPIDeclaresEveryRoute(t *testing.T) {
	// Arrange
	api, _ := newFixture(t)
	engine := gin.New()
	api.Bind(engine.Group(BasePath))
	_, model := loadOpenAPI(t)
	var declared []string
	for path, item := range model.Paths.PathItems.FromOldest() {
		for method := range item.GetOperations().FromOldest() {
			declared = append(declared, strings.ToUpper(method)+" "+path)
		}
	}

	// Act
	var registered []string
	for _, r := range engine.Routes() {
		path := strings.TrimPrefix(r.Path, BasePath)
		for _, param := range []string{"id", "sid", "name", "preset"} {
			path = strings.ReplaceAll(path, ":"+param, "{"+param+"}")
		}
		registered = append(registered, r.Method+" "+path)
	}

	// Assert
	assert.ElementsMatch(t, declared, registered)
}

// The form tags of types.go: every query parameter a route can read.
func queryParameterNames(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile("types.go")
	require.NoError(t, err)
	var names []string
	for _, m := range regexp.MustCompile(`form:"([^",]+)`).FindAllStringSubmatch(string(src), -1) {
		names = append(names, m[1])
	}
	require.NotEmpty(t, names)
	slices.Sort(names)
	return slices.Compact(names)
}

// The request each use case is called with when the route is sent target; nil when none is called. Every use case
// answers with an error, which is enough: only the request matters.
func useCaseRequest(t *testing.T, method, target, body string) any {
	t.Helper()
	api, m := newFixture(t)
	var got any
	mocks := reflect.ValueOf(m).Elem()
	for i := range mocks.NumField() {
		mocks.Field(i).Interface().(interface {
			On(string, ...any) *mock.Call
		}).On("Execute", mock.Anything, mock.Anything).Run(func(args mock.Arguments) { got = args.Get(1) }).Return(nil, errors.New("recorded"))
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", contentTypeJSON)
	newRESTOnlyRouter(t, api).ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func declaredQueryParameters(item *v3.PathItem, op *v3.Operation) []string {
	var declared []string
	for _, p := range slices.Concat(item.Parameters, op.Parameters) {
		if p.In == "query" {
			declared = append(declared, p.Name)
		}
	}
	return declared
}

// The validator lets an undeclared query parameter through, so each operation's declared parameters are compared with
// the ones its route reads: a route reads a parameter when sending it changes the request its use case gets.
func TestOpenAPIDeclaresEveryQueryParameter(t *testing.T) {
	values := map[string]string{
		"offset": "1", "limit": "1", "state": "RUNNING", "name": "release-check", "featureId": featureID, "executionId": executionID, "path": "deploy.feature",
		"project": "features", "commit": "0123abc", "scenario": "deploy.feature",
	}
	bodies := map[string]string{
		"POST /execution":                       string(goldenFile(t, createBodyFixture)),
		"POST /validation":                      string(goldenFile(t, validationBodyFixture)),
		"PATCH /execution/{id}":                 string(goldenFile(t, patchBodyFixture)),
		"POST /project":                         string(goldenFile(t, addProjectBodyFixture)),
		"PATCH /project/{name}":                 string(goldenFile(t, updateProjectBodyFixture)),
		"PATCH /project/{name}/value":           string(goldenFile(t, saveValuesBodyFixture)),
		"POST /project/{name}/preset":           string(goldenFile(t, createPresetBodyFixture)),
		"PATCH /project/{name}/preset/{preset}": string(goldenFile(t, updatePresetBodyFixture)),
		"POST /repository/tree":                 string(goldenFile(t, browseBodyFixture)),
	}
	names := queryParameterNames(t)
	for _, name := range names {
		require.Contains(t, values, name, "no value to send %s with", name)
	}
	_, model := loadOpenAPI(t)
	for path, item := range model.Paths.PathItems.FromOldest() {
		for method, op := range item.GetOperations().FromOldest() {
			method = strings.ToUpper(method)
			t.Run(method+" "+path, func(t *testing.T) {
				// Arrange
				target := BasePath + strings.NewReplacer("{id}", executionID, "{sid}", scenarioID, "{name}", "features", "{preset}", "staging").Replace(path)
				body := bodies[method+" "+path]
				baseline := useCaseRequest(t, method, target, body)

				// Act
				var read []string
				for _, name := range names {
					if !assert.ObjectsAreEqual(baseline, useCaseRequest(t, method, target+"?"+name+"="+values[name], body)) {
						read = append(read, name)
					}
				}

				// Assert
				assert.NotNil(t, baseline, "no use case was called")
				assert.ElementsMatch(t, declaredQueryParameters(item, op), read)
			})
		}
	}
}

func TestOpenAPIDocumentFollowsTheOpenAPISchema(t *testing.T) {
	// Arrange
	doc, _ := loadOpenAPI(t)
	v, errs := validator.NewValidator(doc)
	require.Empty(t, errs)

	// Act
	ok, problems := v.ValidateDocument()

	// Assert
	assert.True(t, ok, validationProblems(problems))
}

// Each top-level golden is a body of one operation: a request, else the response with that status.
func TestRESTGoldensFollowTheOpenAPIContract(t *testing.T) {
	tests := []struct {
		golden  string
		method  string
		target  string
		status  int
		request bool
		// application/json when empty.
		contentType string
	}{
		{golden: "project-list.json", method: http.MethodGet, target: "/project", status: http.StatusOK},
		{golden: "project-get.json", method: http.MethodGet, target: "/project/ci", status: http.StatusOK},
		{golden: "project.json", method: http.MethodPost, target: "/project", status: http.StatusCreated},
		{golden: addProjectBodyFixture, method: http.MethodPost, target: "/project", request: true},
		{golden: updateProjectBodyFixture, method: http.MethodPatch, target: "/project/ci", request: true},
		{golden: saveValuesBodyFixture, method: http.MethodPatch, target: "/project/features/value", request: true},
		{golden: "project-fetch.json", method: http.MethodPost, target: "/project/ci/fetch", status: http.StatusOK},
		{golden: "repository-tree.json", method: http.MethodPost, target: "/repository/tree", status: http.StatusOK},
		{golden: browseBodyFixture, method: http.MethodPost, target: "/repository/tree", request: true},
		{golden: "project-parameter-list.json", method: http.MethodGet, target: "/project/features/parameter", status: http.StatusOK},
		{golden: "project-type-list.json", method: http.MethodGet, target: "/project/features/type", status: http.StatusOK},
		{golden: "project-preset-list.json", method: http.MethodGet, target: "/project/features/preset", status: http.StatusOK},
		{golden: "project-preset-scenario-list.json", method: http.MethodGet, target: "/project/features/preset/staging/scenario", status: http.StatusOK},
		{golden: "project-preset.json", method: http.MethodPost, target: "/project/features/preset", status: http.StatusCreated},
		{golden: "project-preset.json", method: http.MethodPatch, target: "/project/features/preset/stage", status: http.StatusOK},
		{golden: createPresetBodyFixture, method: http.MethodPost, target: "/project/features/preset", request: true},
		{golden: updatePresetBodyFixture, method: http.MethodPatch, target: "/project/features/preset/stage", request: true},
		{golden: "project-file.txt", method: http.MethodGet, target: "/project/features/file?path=deploy.feature", status: http.StatusOK, contentType: contentTypeText},
		{golden: "configuration.json", method: http.MethodGet, target: "/configuration", status: http.StatusOK},
		{golden: createBodyFixture, method: http.MethodPost, target: "/execution", request: true},
		{golden: "execution.json", method: http.MethodPost, target: "/execution", status: http.StatusCreated},
		{golden: "execution.json", method: http.MethodGet, target: "/execution/" + executionID, status: http.StatusOK},
		{golden: patchBodyFixture, method: http.MethodPatch, target: "/execution/" + executionID, request: true},
		{golden: "execution-cancelled.json", method: http.MethodPatch, target: "/execution/" + executionID, status: http.StatusOK},
		{golden: "execution-delete.txt", method: http.MethodDelete, target: "/execution/" + executionID, status: http.StatusNoContent},
		{golden: "execution-list.json", method: http.MethodGet, target: "/execution", status: http.StatusOK},
		{golden: "feature-list.json", method: http.MethodGet, target: "/execution/" + executionID + "/feature", status: http.StatusOK},
		{golden: "info.json", method: http.MethodGet, target: "/info", status: http.StatusOK},
		{golden: "log.json", method: http.MethodGet, target: "/execution/" + executionID + "/scenario/" + scenarioID + "/log", status: http.StatusOK},
		{golden: "plugin.json", method: http.MethodGet, target: "/plugin", status: http.StatusOK},
		{golden: "scenario.json", method: http.MethodGet, target: "/execution/" + executionID + "/scenario/" + scenarioID, status: http.StatusOK},
		{golden: "scenario-failed.json", method: http.MethodGet, target: "/execution/" + executionID + "/scenario/" + failedScenarioID, status: http.StatusOK},
		{golden: "scenario-list.json", method: http.MethodGet, target: "/execution/" + executionID + "/scenario", status: http.StatusOK},
		{golden: "trace.json", method: http.MethodGet, target: "/execution/" + executionID + "/scenario/" + scenarioID + "/trace", status: http.StatusOK},
		{golden: "validation-invalid.json", method: http.MethodPost, target: "/validation", status: http.StatusOK},
		{golden: "validation-ok.json", method: http.MethodPost, target: "/validation", status: http.StatusOK},
		{golden: validationBodyFixture, method: http.MethodPost, target: "/validation", request: true},
		{golden: "vocabulary.json", method: http.MethodGet, target: "/vocabulary", status: http.StatusOK},
	}
	doc, _ := loadOpenAPI(t)
	v, errs := validator.NewValidator(doc, config.WithFormatAssertions())
	require.Empty(t, errs)

	t.Run("every golden is checked", func(t *testing.T) {
		// Arrange
		entries, err := os.ReadDir(filepath.Join("testdata", "golden"))
		require.NoError(t, err)
		checked := []string{"error", "event", "event-stream.txt"}
		for _, tt := range tests {
			checked = append(checked, tt.golden)
		}

		// Act
		var unchecked []string
		for _, e := range entries {
			if !slices.Contains(checked, e.Name()) {
				unchecked = append(unchecked, e.Name())
			}
		}

		// Assert
		assert.Empty(t, unchecked)
	})
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.target+" "+tt.golden, func(t *testing.T) {
			// Arrange
			body := goldenFile(t, tt.golden)
			contentType := cmp.Or(tt.contentType, contentTypeJSON)
			req := httptest.NewRequestWithContext(t.Context(), tt.method, BasePath+tt.target, bytes.NewReader(body))
			req.Header.Set("Content-Type", contentType)
			res := &http.Response{
				StatusCode: tt.status,
				Header:     http.Header{"Content-Type": {contentType}},
				Body:       io.NopCloser(bytes.NewReader(body)),
			}

			// Act
			var ok bool
			var problems []*liberrors.ValidationError
			if tt.request {
				ok, problems = v.ValidateHttpRequestSync(req)
			} else {
				ok, problems = v.ValidateHttpResponse(req, res)
			}

			// Assert
			assert.True(t, ok, validationProblems(problems))
		})
	}
}

func TestErrorGoldensFollowTheOpenAPIErrorSchema(t *testing.T) {
	_, model := loadOpenAPI(t)
	schema := model.Components.Schemas.GetOrZero("Error").Schema()
	names, err := filepath.Glob(filepath.Join("testdata", "golden", "error", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, names)
	for _, name := range names {
		t.Run(filepath.Base(name), func(t *testing.T) {
			// Arrange
			body := goldenFile(t, "error/"+filepath.Base(name))

			// Act
			ok, problems := schema_validation.NewSchemaValidator(config.WithFormatAssertions()).ValidateSchemaBytes(schema, body)

			// Assert
			assert.True(t, ok, validationProblems(problems))
		})
	}
}

// An event golden is named after its eventType, which is the name of its envelope's schema.
func TestEventGoldensFollowTheirOpenAPIEnvelope(t *testing.T) {
	_, model := loadOpenAPI(t)
	names, err := filepath.Glob(filepath.Join("testdata", "golden", "event", "*.json"))
	require.NoError(t, err)
	require.NotEmpty(t, names)
	for _, name := range names {
		eventType := strings.TrimSuffix(filepath.Base(name), ".json")
		t.Run(eventType, func(t *testing.T) {
			// Arrange
			proxy := model.Components.Schemas.GetOrZero(eventType)
			require.NotNil(t, proxy, "no schema named %s", eventType)
			body := goldenFile(t, "event/"+eventType+".json")

			// Act
			ok, problems := schema_validation.NewSchemaValidator(config.WithFormatAssertions()).ValidateSchemaBytes(proxy.Schema(), body)

			// Assert
			assert.True(t, ok, validationProblems(problems))
		})
	}
}

// Each frame's data is checked against the Event union, and its id and event lines against the envelope.
func TestEventStreamGoldenFollowsTheOpenAPIEvent(t *testing.T) {
	// Arrange
	_, model := loadOpenAPI(t)
	schema := model.Components.Schemas.GetOrZero("Event").Schema()
	scanner := bufio.NewScanner(bytes.NewReader(goldenFile(t, "event-stream.txt")))
	scanner.Buffer(nil, 1<<20)
	frame := map[string]string{}
	frames := 0

	// Act
	for scanner.Scan() {
		line := scanner.Text()
		if line != "" {
			field, value, _ := strings.Cut(line, ": ")
			frame[field] = value
			continue
		}
		frames++
		ok, problems := schema_validation.NewSchemaValidator(config.WithFormatAssertions()).ValidateSchemaString(schema, frame["data"])
		assert.True(t, ok, "frame %d: %s", frames, validationProblems(problems))
		var envelope struct {
			EventID   string `json:"eventId"`
			EventType string `json:"eventType"`
		}
		require.NoError(t, json.Unmarshal([]byte(frame["data"]), &envelope))
		assert.Equal(t, frame["id"], envelope.EventID, "frame %d", frames)
		assert.Equal(t, frame["event"], envelope.EventType, "frame %d", frames)
		frame = map[string]string{}
	}

	// Assert
	require.NoError(t, scanner.Err())
	assert.Positive(t, frames)
}
