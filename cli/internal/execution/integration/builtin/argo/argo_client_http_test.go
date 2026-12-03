package argo

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
)

const testNamespace = "ci"

func decode(t *testing.T, r *http.Request, v any) {
	t.Helper()
	require.NoError(t, json.NewDecoder(r.Body).Decode(v))
}

func TestNewHTTPClientRejectsABadURL(t *testing.T) {
	// Arrange
	bad := "://argo"

	// Act
	_, err := NewHTTPClient(bad, testNamespace, "", http.DefaultClient)

	// Assert
	require.ErrorContains(t, err, `argo: url "://argo"`)
}

func TestWorkflowsURL(t *testing.T) {
	tests := []struct {
		name, base string
	}{
		{name: "a base without a slash", base: "https://argo.test"},
		{name: "a base with a slash", base: "https://argo.test/"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			base := tt.base

			// Act
			got := WorkflowsURL(base, "ci")

			// Assert
			assert.Equal(t, "https://argo.test/workflows/ci/", got)
		})
	}
}

func TestHTTPClientTemplates(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("GET", "/api/v1/workflow-templates/ci")).Return(func(r *http.Request) (*http.Response, error) {
		assert.Equal(t, "Bearer s3cr3t", r.Header.Get("Authorization"))
		return jsonResponse(http.StatusOK, map[string]any{"items": []map[string]any{{"metadata": map[string]any{"name": "ci"}}, {"metadata": map[string]any{"name": "release"}}}})(r)
	})

	// Act
	got, err := c.Templates(t.Context())

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"ci", "release"}, got)
}

func TestHTTPClientSubmit(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("POST", "/api/v1/workflows/ci/submit")).Return(func(r *http.Request) (*http.Response, error) {
		var body struct {
			Namespace     string `json:"namespace"`
			ResourceKind  string `json:"resourceKind"`
			ResourceName  string `json:"resourceName"`
			SubmitOptions struct {
				Parameters []string `json:"parameters"`
			} `json:"submitOptions"`
		}
		decode(t, r, &body)
		assert.Equal(t, testNamespace, body.Namespace)
		assert.Equal(t, "WorkflowTemplate", body.ResourceKind)
		assert.Equal(t, "ci", body.ResourceName)
		assert.Equal(t, []string{"git-ref=main"}, body.SubmitOptions.Parameters)
		return jsonResponse(http.StatusOK, map[string]any{"metadata": map[string]any{"name": testWorkflow}})(r)
	})

	// Act
	got, err := c.Submit(t.Context(), "ci", []string{"git-ref=main"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, testWorkflow, got.Metadata.Name)
}

func TestHTTPClientWorkflow(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("GET", "/api/v1/workflows/ci/ci-x7k2p")).Return(func(r *http.Request) (*http.Response, error) {
		return bodyResponse(http.StatusOK, "application/json", `{
			"metadata": {"name": "ci-x7k2p"},
			"status": {
				"phase": "Running",
				"startedAt": "2026-11-21T10:00:00Z",
				"finishedAt": null,
				"nodes": {"ci-x7k2p-1": {"id": "ci-x7k2p-1", "name": "ci-x7k2p.build", "displayName": "build", "type": "Pod", "phase": "Succeeded", "templateName": "build"}},
				"storedTemplates": {"namespaced/ci/approve": {"name": "approve", "suspend": {}}}
			}
		}`)(r)
	})

	// Act
	got, err := c.Workflow(t.Context(), testWorkflow)

	// Assert
	require.NoError(t, err)
	assert.Equal(t, "Running", got.Status.Phase)
	assert.Equal(t, start, *got.Status.StartedAt)
	assert.Nil(t, got.Status.FinishedAt)
	assert.Equal(t, Node{ID: "ci-x7k2p-1", Name: "ci-x7k2p.build", DisplayName: "build", Type: nodePod, Phase: "Succeeded", TemplateName: "build"}, got.Status.Nodes["ci-x7k2p-1"])
	assert.Equal(t, Template{Name: "approve", Suspend: &Suspend{}}, got.Status.StoredTemplates["namespaced/ci/approve"])
}

func TestHTTPClientLog(t *testing.T) {
	long := strings.Repeat("x", 2*1024*1024)
	tests := []struct {
		name    string
		body    string
		want    string
		wantMsg string
	}{
		{name: "lines streamed as JSON", body: `{"result":{"content":"building","podName":"p"}}` + "\n\n" + `{"result":{"content":"built ok","podName":"p"}}` + "\n", want: "building\nbuilt ok\n"},
		{name: "no log", body: ""},
		{name: "a line over 1 MiB", body: `{"result":{"content":"` + long + `"}}` + "\n", want: long + "\n"},
		{name: "a line that is not JSON", body: "oops\n", wantMsg: `argo: log of pod "ci-x7k2p-build-1"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c, rt := newArgoClient(t)
			rt.On("RoundTrip", request("GET", "/api/v1/workflows/ci/ci-x7k2p/log")).Return(func(r *http.Request) (*http.Response, error) {
				assert.Equal(t, "ci-x7k2p-build-1", r.URL.Query().Get("podName"))
				assert.Equal(t, "main", r.URL.Query().Get("logOptions.container"))
				return bodyResponse(http.StatusOK, "", tt.body)(r)
			})

			var got bytes.Buffer

			// Act
			err := c.Log(t.Context(), testWorkflow, "ci-x7k2p-build-1", &got)

			// Assert
			if tt.wantMsg != "" {
				require.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.String())
		})
	}
}

func TestHTTPClientLogWriteFails(t *testing.T) {
	// Arrange
	failing := &builtinmock.MockBasedWriter{}
	failing.On("Write", mock.Anything).Return(0, errBoom)
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("GET", "/api/v1/workflows/ci/ci-x7k2p/log")).Return(func(r *http.Request) (*http.Response, error) {
		return bodyResponse(http.StatusOK, "", `{"result":{"content":"building"}}`+"\n")(r)
	})

	// Act
	err := c.Log(t.Context(), testWorkflow, "p", failing)

	// Assert
	require.ErrorIs(t, err, errBoom)
	assert.ErrorContains(t, err, `argo: log of pod "p"`)
}

func TestHTTPClientSetOutputs(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("PUT", "/api/v1/workflows/ci/ci-x7k2p/set")).Return(func(r *http.Request) (*http.Response, error) {
		var body map[string]string
		decode(t, r, &body)
		assert.Equal(t, map[string]string{
			"name":              testWorkflow,
			"namespace":         testNamespace,
			"nodeFieldSelector": "id=ci-x7k2p-2",
			"outputParameters":  `{"approver":"qa"}`,
		}, body)
		return jsonResponse(http.StatusOK, map[string]any{})(r)
	})

	// Act
	err := c.SetOutputs(t.Context(), testWorkflow, "ci-x7k2p-2", map[string]string{"approver": "qa"})

	// Assert
	require.NoError(t, err)
}

func TestHTTPClientResume(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("PUT", "/api/v1/workflows/ci/ci-x7k2p/resume")).Return(func(r *http.Request) (*http.Response, error) {
		var body map[string]string
		decode(t, r, &body)
		assert.Equal(t, map[string]string{"name": testWorkflow, "namespace": testNamespace, "nodeFieldSelector": "id=ci-x7k2p-2"}, body)
		return jsonResponse(http.StatusOK, map[string]any{})(r)
	})

	// Act
	err := c.Resume(t.Context(), testWorkflow, "ci-x7k2p-2")

	// Assert
	require.NoError(t, err)
}

func TestHTTPClientStop(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("PUT", "/api/v1/workflows/ci/ci-x7k2p/stop")).Return(func(r *http.Request) (*http.Response, error) {
		var body map[string]string
		decode(t, r, &body)
		assert.Equal(t, map[string]string{"name": testWorkflow, "namespace": testNamespace}, body)
		return jsonResponse(http.StatusOK, map[string]any{})(r)
	})

	// Act
	err := c.Stop(t.Context(), testWorkflow)

	// Assert
	require.NoError(t, err)
}

func TestHTTPClientReportsTheServerError(t *testing.T) {
	tests := []struct {
		name    string
		route   string
		call    func(*testing.T, *HTTPClient) error
		wantMsg string
	}{
		{"templates", "GET /api/v1/workflow-templates/ci", func(t *testing.T, c *HTTPClient) error { _, err := c.Templates(t.Context()); return err }, "argo: workflow templates"},
		{"submit", "POST /api/v1/workflows/ci/submit", func(t *testing.T, c *HTTPClient) error { _, err := c.Submit(t.Context(), "ci", nil); return err }, `argo: submit "ci"`},
		{"workflow", "GET /api/v1/workflows/ci/ci-x7k2p", func(t *testing.T, c *HTTPClient) error { _, err := c.Workflow(t.Context(), testWorkflow); return err }, `argo: workflow "ci-x7k2p"`},
		{"log", "GET /api/v1/workflows/ci/ci-x7k2p/log", func(t *testing.T, c *HTTPClient) error { return c.Log(t.Context(), testWorkflow, "p", io.Discard) }, `argo: log of pod "p"`},
		{"set", "PUT /api/v1/workflows/ci/ci-x7k2p/set", func(t *testing.T, c *HTTPClient) error {
			return c.SetOutputs(t.Context(), testWorkflow, "n", map[string]string{"a": "b"})
		}, `argo: set the outputs of node "n"`},
		{"resume", "PUT /api/v1/workflows/ci/ci-x7k2p/resume", func(t *testing.T, c *HTTPClient) error { return c.Resume(t.Context(), testWorkflow, "n") }, `argo: resume node "n"`},
		{"stop", "PUT /api/v1/workflows/ci/ci-x7k2p/stop", func(t *testing.T, c *HTTPClient) error { return c.Stop(t.Context(), testWorkflow) }, `argo: stop workflow "ci-x7k2p"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			c, rt := newArgoClient(t)
			method, path, _ := strings.Cut(tt.route, " ")
			rt.On("RoundTrip", request(method, path)).Return(func(r *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusForbidden, map[string]any{"message": "not allowed"})(r)
			})

			// Act
			err := tt.call(t, c)

			// Assert
			require.ErrorIs(t, err, errAPI)
			assert.ErrorContains(t, err, tt.wantMsg)
			assert.ErrorContains(t, err, "403 Forbidden: not allowed")
		})
	}
}

func TestHTTPClientRejectsAnAnswerThatIsNotJSON(t *testing.T) {
	// Arrange
	c, rt := newArgoClient(t)
	rt.On("RoundTrip", request("GET", "/api/v1/workflows/ci/ci-x7k2p")).Return(func(r *http.Request) (*http.Response, error) {
		return bodyResponse(http.StatusOK, "", "<html>")(r)
	})

	// Act
	_, err := c.Workflow(t.Context(), testWorkflow)

	// Assert
	require.ErrorContains(t, err, "decode the answer")
}

func TestHTTPClientSendsNoTokenWhenThereIsNone(t *testing.T) {
	// Arrange
	rt := &builtinmock.MockBasedRoundTripper{}
	rt.Test(t)
	rt.On("RoundTrip", request("GET", "/api/v1/workflow-templates/ci")).Return(func(r *http.Request) (*http.Response, error) {
		assert.Empty(t, r.Header.Get("Authorization"))
		return jsonResponse(http.StatusOK, map[string]any{})(r)
	})
	c, err := NewHTTPClient("https://argo.test", testNamespace, "", &http.Client{Transport: rt})
	require.NoError(t, err)

	// Act
	_, err = c.Templates(t.Context())

	// Assert
	require.NoError(t, err)
}
