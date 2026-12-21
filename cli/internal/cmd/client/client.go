// Package client is the commands' client of a running Sauron's web API (api/web/v1/openapi.yaml): it sends a
// request, decodes the answer and turns a refusal into an error that says what went wrong.
package client

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// The longest a probe waits for a server's answer: a server on loopback answers at once or is not there.
const probeTimeout = 2 * time.Second

// The hosts the web API answers to: it refuses any other Host.
var loopbackHosts = []string{"127.0.0.1", "localhost"}

// A Sauron server at one address. Every call goes through the http client it was given.
type Client struct {
	http *http.Client
	base *url.URL
}

// The server's information, as GET /info answers it.
type Info struct {
	Version            string `json:"version"`
	Hash               string `json:"hash,omitempty"`
	Home               string `json:"home"`
	MaximumConcurrency int    `json:"maximumConcurrency"`
	Repository         struct {
		Kind string `json:"kind,omitempty"`
	} `json:"repository"`
	Engine struct {
		Name string `json:"name,omitempty"`
		Kind string `json:"kind,omitempty"`
	} `json:"engine"`
	// When the server started; zero from a server older than 2.0.
	StartDate time.Time `json:"startDate"`
}

// An answer: its body, raw, as the API sent it, and its total count when the route pages.
type Response struct {
	Body  []byte
	Total int
}

// The address a command reaches when --server is not given.
func DefaultServer(port int) string {
	return "http://127.0.0.1:" + strconv.Itoa(port)
}

// Refuses an address that is not http on one of the hosts the web API answers to, with a port.
func New(httpClient *http.Client, server string) (*Client, error) {
	u, err := url.Parse(server)
	if err != nil {
		return nil, fmt.Errorf("--server %q is not a URL: %w", server, err)
	}
	if u.Scheme != "http" || u.Port() == "" || !isLoopback(u.Hostname()) || (u.Path != "" && u.Path != "/") || u.User != nil || u.RawQuery != "" {
		return nil, fmt.Errorf("--server %q: Sauron answers only on http://127.0.0.1:<port> or http://localhost:<port>", server)
	}
	u.Path = "/api/v1"
	return &Client{http: httpClient, base: u}, nil
}

// The address the client reaches, as the user would type it.
func (c *Client) Server() string {
	return c.base.Scheme + "://" + c.base.Host
}

// True when a Sauron server answers GET /info with JSON within the probe's timeout; any other answer, a refusal or a
// timeout included, is not one.
func (c *Client) Answers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	_, err := c.Info(ctx)
	return err == nil
}

func (c *Client) Info(ctx context.Context) (Info, error) {
	var info Info
	resp, err := c.Get(ctx, "/info", nil)
	if err != nil {
		return Info{}, err
	}
	if err := json.Unmarshal(resp.Body, &info); err != nil {
		return Info{}, fmt.Errorf("%s: read the server's information: %w", c.Server(), err)
	}
	return info, nil
}

func (c *Client) Get(ctx context.Context, path string, query url.Values) (Response, error) {
	return c.Do(ctx, http.MethodGet, path, query, nil)
}

// Sends body, when not nil, as JSON. A status of 400 or more is an *APIError; a server that does not answer is an
// *UnreachableError.
func (c *Client) Do(ctx context.Context, method, path string, query url.Values, body any) (Response, error) {
	req, err := c.newRequest(ctx, method, path, query, body)
	if err != nil {
		return Response{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() == nil && isUnreachable(err) {
			return Response{}, &UnreachableError{Server: c.Server(), Err: err}
		}
		return Response{}, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("%s %s: read the answer: %w", method, path, err)
	}
	if resp.StatusCode >= http.StatusBadRequest {
		return Response{}, newAPIError(resp.StatusCode, data)
	}
	if mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type")); len(data) > 0 && (err != nil || mediaType != "application/json") {
		return Response{}, &UnreachableError{Server: c.Server(), Err: errNotSauron}
	}
	total, _ := strconv.Atoi(resp.Header.Get("X-Total-Count"))
	return Response{Body: data, Total: total}, nil
}

func (c *Client) newRequest(ctx context.Context, method, path string, query url.Values, body any) (*http.Request, error) {
	u := *c.base
	u.Path += path
	u.RawQuery = query.Encode()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("%s %s: encode the request: %w", method, path, err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), reader)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func isLoopback(host string) bool {
	for _, h := range loopbackHosts {
		if host == h {
			return true
		}
	}
	return false
}

// A refused or reset connection, a timeout, or a name that does not resolve: nothing that answers as Sauron.
func isUnreachable(err error) bool {
	var opErr *net.OpError
	var dnsErr *net.DNSError
	return errors.As(err, &opErr) || errors.As(err, &dnsErr) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
}
