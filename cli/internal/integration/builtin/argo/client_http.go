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

var ErrAPI = errors.New(providerName + ": the Argo Server failed the call")

type HTTPClient struct {
	base      *url.URL
	namespace string
	token     string
	http      *http.Client
}

// WorkflowsURL is the web address of the workflows of namespace, to which a workflow's name is appended.
func WorkflowsURL(baseURL, namespace string) string {
	return strings.TrimSuffix(baseURL, "/") + "/workflows/" + namespace + "/"
}

// A non-empty token is sent as a bearer token; hc is used as it is, such as the graph's traced one.
func NewHTTPClient(baseURL, namespace, token string, hc *http.Client) (*HTTPClient, error) {
	u, err := url.Parse(strings.TrimSuffix(baseURL, "/"))
	if err != nil {
		return nil, fmt.Errorf(providerName+": url %q: %w", baseURL, err)
	}
	return &HTTPClient{base: u, namespace: namespace, token: token, http: hc}, nil
}

func (c *HTTPClient) Templates(ctx context.Context) ([]string, error) {
	var list struct {
		Items []struct {
			Metadata Metadata `json:"metadata"`
		} `json:"items"`
	}
	if err := c.call(ctx, http.MethodGet, c.path("workflow-templates"), nil, nil, &list); err != nil {
		return nil, fmt.Errorf(providerName+": workflow templates: %w", err)
	}
	names := make([]string, 0, len(list.Items))
	for _, t := range list.Items {
		names = append(names, t.Metadata.Name)
	}
	return names, nil
}

func (c *HTTPClient) Submit(ctx context.Context, template string, parameters []string) (*Workflow, error) {
	body := map[string]any{
		"namespace":     c.namespace,
		"resourceKind":  "WorkflowTemplate",
		"resourceName":  template,
		"submitOptions": map[string]any{"parameters": parameters},
	}
	var wf Workflow
	if err := c.call(ctx, http.MethodPost, c.path("workflows", "submit"), nil, body, &wf); err != nil {
		return nil, fmt.Errorf(providerName+": submit %q: %w", template, err)
	}
	return &wf, nil
}

func (c *HTTPClient) Workflow(ctx context.Context, name string) (*Workflow, error) {
	var wf Workflow
	if err := c.call(ctx, http.MethodGet, c.path("workflows", name), nil, nil, &wf); err != nil {
		return nil, fmt.Errorf(providerName+": workflow %q: %w", name, err)
	}
	return &wf, nil
}

// The Argo Server streams the log as one JSON object per line.
func (c *HTTPClient) Log(ctx context.Context, workflow, pod string, w io.Writer) error {
	q := url.Values{"podName": {pod}, "logOptions.container": {"main"}}
	err := c.stream(ctx, c.path("workflows", workflow, "log"), q, func(line []byte) error {
		var entry struct {
			Result struct {
				Content string `json:"content"`
			} `json:"result"`
		}
		if err := json.Unmarshal(line, &entry); err != nil {
			return err //nolint:wrapcheck // wrapped below
		}
		_, err := io.WriteString(w, entry.Result.Content+"\n")
		return err //nolint:wrapcheck // wrapped below
	})
	if err != nil {
		return fmt.Errorf(providerName+": log of pod %q: %w", pod, err)
	}
	return nil
}

func (c *HTTPClient) SetOutputs(ctx context.Context, workflow, node string, outputs map[string]string) error {
	values, err := json.Marshal(outputs)
	if err != nil {
		return fmt.Errorf(providerName+": outputs of node %q: %w", node, err)
	}
	body := c.nodeBody(workflow, node)
	body["outputParameters"] = string(values)
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "set"), nil, body, nil); err != nil {
		return fmt.Errorf(providerName+": set the outputs of node %q: %w", node, err)
	}
	return nil
}

func (c *HTTPClient) Resume(ctx context.Context, workflow, node string) error {
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "resume"), nil, c.nodeBody(workflow, node), nil); err != nil {
		return fmt.Errorf(providerName+": resume node %q: %w", node, err)
	}
	return nil
}

func (c *HTTPClient) Stop(ctx context.Context, workflow string) error {
	body := map[string]any{"name": workflow, "namespace": c.namespace}
	if err := c.call(ctx, http.MethodPut, c.path("workflows", workflow, "stop"), nil, body, nil); err != nil {
		return fmt.Errorf(providerName+": stop workflow %q: %w", workflow, err)
	}
	return nil
}

// A node field selector picks the node of workflow by ID.
func (c *HTTPClient) nodeBody(workflow, node string) map[string]any {
	return map[string]any{"name": workflow, "namespace": c.namespace, "nodeFieldSelector": "id=" + node}
}

func (c *HTTPClient) path(kind string, elems ...string) string {
	var p strings.Builder
	_, _ = p.WriteString("/api/v1/" + kind + "/" + url.PathEscape(c.namespace))
	for _, e := range elems {
		_, _ = p.WriteString("/" + url.PathEscape(e))
	}
	return p.String()
}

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

// Any other answer is an ErrAPI with the server's message.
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
