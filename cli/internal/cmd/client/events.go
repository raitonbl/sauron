package client

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// What run sends: POST /execution's CreateExecutionRequest.
type CreateExecution struct {
	Name               string            `json:"name"`
	Project            string            `json:"project"`
	Scenario           []string          `json:"scenario,omitempty"`
	Parameters         map[string]string `json:"parameters,omitempty"`
	Preset             string            `json:"preset,omitempty"`
	MaximumConcurrency int               `json:"maximumConcurrency,omitempty"`
}

// Schedules an execution of a project in home; the server refuses a name taken, a parameter with no value and an
// invalid project, and says why.
func (c *Client) CreateExecution(ctx context.Context, req CreateExecution) (Item[Execution], error) {
	return send[Execution](ctx, c, http.MethodPost, "/execution", req)
}

// Signals on the returned channel each time the server sends an event of the execution, coalescing those that come
// while the last one is unread; the channel closes when the stream ends or ctx does. Following is best effort: the
// caller reads the execution itself on each signal.
func (c *Client) Changes(ctx context.Context, executionID string) (<-chan struct{}, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/event", url.Values{"executionId": {executionID}}, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() == nil && isUnreachable(err) {
			return nil, &UnreachableError{Server: c.Server(), Err: err}
		}
		return nil, fmt.Errorf("GET /event: %w", err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		defer func() { _ = resp.Body.Close() }()
		data := make([]byte, 4096)
		n, _ := resp.Body.Read(data)
		return nil, newAPIError(resp.StatusCode, data[:n])
	}
	changes := make(chan struct{}, 1)
	go func() {
		defer close(changes)
		defer func() { _ = resp.Body.Close() }()
		lines := bufio.NewScanner(resp.Body)
		lines.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for lines.Scan() {
			if !strings.HasPrefix(lines.Text(), "data:") {
				continue
			}
			select {
			case changes <- struct{}{}:
			default:
			}
		}
	}()
	return changes, nil
}
