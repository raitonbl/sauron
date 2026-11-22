package argo

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ErrAPI is returned when the Argo Server answers a call with an error.
var ErrAPI = errors.New("argo: the Argo Server failed the call")

// HTTPClient is the Client of an Argo Server's REST API, in one namespace.
type HTTPClient struct {
	base      *url.URL
	namespace string
	token     string
	http      *http.Client
}

// NewHTTPClient returns the Client of the Argo Server at baseURL, in namespace. A
// token, when not empty, is sent as a bearer token; hc is the HTTP client to use, as it
// is, such as the graph's traced one; nil means http.DefaultClient, untraced.
func NewHTTPClient(baseURL, namespace, token string, hc *http.Client) (*HTTPClient, error) {
	u, err := url.Parse(strings.TrimSuffix(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf("argo: url %q: %w", baseURL, err)
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	return &HTTPClient{base: u, namespace: namespace, token: token, http: hc}, nil
}

// Templates implements Client.
func (c *HTTPClient) Templates(ctx context.Context) ([]string, error) {
	var list struct {
		Items []struct {
			Metadata Metadata `json:"metadata"`
		} `json:"items"`
	}
	if err := c.call(ctx, http.MethodGet, c.path("workflow-templates"), nil, nil, &list); err != nil {
		return nil, fmt.Errorf("argo: workflow templates: %w", err)
	}
	names := make([]string, 0, len(list.Items))
	for _, t := range list.Items {
		names = append(names, t.Metadata.Name)
	}
	return names, nil
}

// Submit implements Client.
func (c *HTTPClient) Submit(ctx context.Context, template string, parameters []string) (*Workflow, error) {
	body := map[string]any{
		"namespace":     c.namespace,
		"resourceKind":  "WorkflowTemplate",
		"resourceName":  template,
		"submitOptions": map[string]any{"parameters": parameters},
	}
	var wf Workflow
	if err := c.call(ctx, http.MethodPost, c.path("workflows", "submit"), nil, body, &wf); err != nil {
		return nil, fmt.Errorf("argo: submit %q: %w", template, err)
	}
	return &wf, nil
}

// Workflow implements Client.
func (c *HTTPClient) Workflow(ctx context.Context, name string) (*Workflow, error) {
	var wf Workflow
	if err := c.call(ctx, http.MethodGet, c.path("workflows", name), nil, nil, &wf); err != nil {
		return nil, fmt.Errorf("argo: workflow %q: %w", name, err)
	}
	return &wf, nil
}

// Log implements Client. The Argo Server streams the log as one JSON object per line.
func (c *HTTPClient) Log(ctx context.Context, workflow, pod string) (string, error) {
	q := url.Values{"podName": {pod}, "logOptions.container": {"main"}}
	var log strings.Builder
	err := c.stream(ctx, c.path("workflows", workflow, "log"), q, func(line []byte) error {
		var entry struct {
			Result struct {
				Content string `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return err //nolint:wrapcheck // wrapped below
		}
		log.WriteString(entry.Result.Content)
		log.WriteByte('\n')
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("argo: log of pod %q: %w", pod, err)
	}
	return log.String(), nil
}

// SetOutputs implements Client.
func (c *HTTPClient) SetOutputs(ctx context.Context, workflow, node string, outputs map[string]string) error {
	values, err := json.Marshal(outputs)
	if err != nil {
		return fmt.Errorf("argo: outputs of node %q: %w", node, err)
	}
	body := c.nodeBody(workflow, node)
	body["outputParameters"] = string(values)
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "set"), nil, body, nil); err != nil {
		return fmt.Errorf("argo: set the outputs of node %q: %w", node, err)
	}
	return nil
}

// Resume implements Client.
func (c *HTTPClient) Resume(ctx context.Context, workflow, node string) error {
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "resume"), nil, c.nodeBody(workflow, node), nil); err != nil {
		return fmt.Errorf("argo: resume node %q: %w", node, err)
	}
	return nil
}

// Stop implements Client.
func (c *HTTPClient) Stop(ctx context.Context, workflow string) error {
	body := map[string]any{"name": workflow, "namespace": c.namespace}
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "stop"), nil, body, nil); err != nil {
		return fmt.Errorf("argo: stop workflow %q: %w", workflow, err)
	}
	return nil
}

// nodeBody is the body of a call on one node of workflow, which a node field selector
// picks by ID.
func (c *HTTPClient) nodeBody(workflow, node string) map[string]any {
	return map[string]any{"name": workflow, "namespace": c.namespace, "nodeFieldSelector": "id=" + node}
}

// path is the API path of a resource kind in the namespace, then elems.
func (c *HTTPClient) path(kind string, elems ...string) string {
	var p strings.Builder
	_, _ = p.WriteString("/api/v1/" + kind + "/" + url.PathEscape(c.namespace))
	for _, e := range elems {
		_, _ = p.WriteString("/" + url.PathEscape(e))
	}
	return p.String()
}

// call sends body, as JSON, and decodes the answer into out, when not nil.
func (c *HTTPClient) call(ctx context.Context, method, path string, q url.Values, body, out any) error {
	res, err := c.send(ctx, method, path, q, body)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if out == nil {
		return nil
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return fmt.Errorf("decode the answer: %w", err)
	}
	return nil
}

// stream calls each for every line of the answer.
func (c *HTTPClient) stream(ctx context.Context, path string, q url.Values, each func([]byte) error) error {
	res, err := c.send(ctx, http.MethodGet, path, q, nil)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for lines.Scan() {
		if len(bytes.TrimSpace(lines.Bytes())) == 0 {
			continue
		}
		if err := each(lines.Bytes()); err != nil {
			return err
		}
	}
	return lines.Err() //nolint:wrapcheck // wrapped by the caller
}

// send sends a request and returns a successful answer; any other is an ErrAPI with
// the server's message.
func (c *HTTPClient) send(ctx context.Context, method, path string, q url.Values, body any) (*http.Response, error) {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode the request: %w", err)
		}
		payload = bytes.NewReader(b)
	}
	u := *c.base
	u.Path += path
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, method, u.String(), payload)
	if err != nil {
		return nil, fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err //nolint:wrapcheck // wrapped by the caller
	}
	if res.StatusCode >= http.StatusOK && res.StatusCode < http.StatusMultipleChoices {
		return res, nil
	}
	defer func() { _ = res.Body.Close() }()
	var answer struct {
		Message string `json:"message"`
	}
	_ = json.NewDecoder(res.Body).Decode(&answer)
	return nil, fmt.Errorf("%w: %s: %s", ErrAPI, res.Status, answer.Message)
}
