package usecase

import (
	"bytes"
	"context"
	"encoding/json"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/raitonbl/sauron/cli/internal/service"
)

// maxParentHops bounds the walk from a request to its step, which also ends a cycle.
const maxParentHops = 64

type ReadScenarioTraceRequest struct{ ExecutionID, ScenarioID string }

type Trace struct {
	TraceID   string      `json:"traceId,omitempty"`
	StartDate time.Time   `json:"startDate,omitzero"`
	Duration  int64       `json:"duration,omitzero"`
	Step      []TraceStep `json:"step,omitempty"`
	// Request holds the requests under no step.
	Request []TraceHTTPRequest `json:"request,omitempty"`
}

type TraceStep struct {
	Index     int                `json:"index"`
	Keyword   string             `json:"keyword,omitempty"`
	Text      string             `json:"text,omitempty"`
	State     string             `json:"state,omitempty"`
	StartDate time.Time          `json:"startDate,omitzero"`
	Duration  int64              `json:"duration,omitzero"`
	Request   []TraceHTTPRequest `json:"request,omitempty"`
}

type TraceHTTPRequest struct {
	Method    string    `json:"method,omitempty"`
	URL       string    `json:"url,omitempty"`
	Status    int       `json:"status,omitzero"`
	StartDate time.Time `json:"startDate,omitzero"`
	Duration  int64     `json:"duration"`
}

type ReadScenarioTraceResult = Trace

type readScenarioTraceUseCase struct {
	executions service.ExecutionService
}

func newReadScenarioTraceUseCase(executions service.ExecutionService) UseCase[ReadScenarioTraceRequest, *ReadScenarioTraceResult] {
	return &readScenarioTraceUseCase{executions: executions}
}

func (u *readScenarioTraceUseCase) Execute(_ context.Context, req ReadScenarioTraceRequest) (*ReadScenarioTraceResult, error) {
	lines, scenario, err := scenarioFile(u.executions, req.ExecutionID, req.ScenarioID, "traces.jsonl")
	if err != nil {
		return nil, err
	}
	trace, stepOfSpan := u.traceSkeletonOf(scenario)
	parent := map[string]string{}
	type located struct {
		parentSpanID string
		request      TraceHTTPRequest
	}
	var requests []located
	for _, line := range lines {
		span, ok := u.decodeSpan(line)
		if !ok {
			continue
		}
		parent[span.SpanID] = span.ParentSpanID
		if r, ok := span.request(); ok {
			requests = append(requests, located{parentSpanID: span.ParentSpanID, request: r})
		}
	}
	for _, r := range requests {
		if i, ok := u.owningStep(r.parentSpanID, parent, stepOfSpan); ok {
			trace.Step[i].Request = append(trace.Step[i].Request, r.request)
			continue
		}
		trace.Request = append(trace.Request, r.request)
	}
	byStart := func(a, b TraceHTTPRequest) int { return a.StartDate.Compare(b.StartDate) }
	for i := range trace.Step {
		slices.SortStableFunc(trace.Step[i].Request, byStart)
	}
	slices.SortStableFunc(trace.Request, byStart)
	return trace, nil
}

// traceSkeletonOf is the trace without requests and the position in Step of each step's span.
func (u *readScenarioTraceUseCase) traceSkeletonOf(s service.ScenarioState) (*Trace, map[string]int) {
	trace := &Trace{TraceID: s.TraceID, StartDate: utc(s.StartDate), Duration: s.Duration.Milliseconds()}
	stepOfSpan := map[string]int{}
	for _, step := range s.Steps {
		if step.State == "" {
			continue
		}
		if step.SpanID != "" {
			stepOfSpan[step.SpanID] = len(trace.Step)
		}
		trace.Step = append(trace.Step, TraceStep{
			Index:     step.Index,
			Keyword:   step.Keyword,
			Text:      step.Text,
			State:     string(step.State),
			StartDate: utc(step.StartDate),
			Duration:  step.Duration.Milliseconds(),
		})
	}
	return trace, stepOfSpan
}

// owningStep walks up from spanID to the first step's span; an ancestor not written yet ends the walk.
func (u *readScenarioTraceUseCase) owningStep(spanID string, parent map[string]string, stepOfSpan map[string]int) (int, bool) {
	for range maxParentHops {
		if spanID == "" {
			return 0, false
		}
		if i, ok := stepOfSpan[spanID]; ok {
			return i, true
		}
		next, ok := parent[spanID]
		if !ok {
			return 0, false
		}
		spanID = next
	}
	return 0, false
}

type otlpSpan struct {
	SpanID            string          `json:"spanId"`
	ParentSpanID      string          `json:"parentSpanId"`
	StartTimeUnixNano string          `json:"startTimeUnixNano"`
	EndTimeUnixNano   string          `json:"endTimeUnixNano"`
	Attributes        []otlpAttribute `json:"attributes"`
}

type otlpAttribute struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string `json:"stringValue"`
		// IntValue is a decimal string in OTLP JSON; a number is accepted too.
		IntValue json.RawMessage `json:"intValue"`
	} `json:"value"`
}

// decodeSpan reads the one span at resourceSpans[0].scopeSpans[0].spans[0].
func (u *readScenarioTraceUseCase) decodeSpan(line []byte) (otlpSpan, bool) {
	var doc struct {
		ResourceSpans []struct {
			ScopeSpans []struct {
				Spans []otlpSpan `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	}
	if err := json.Unmarshal(line, &doc); err != nil ||
		len(doc.ResourceSpans) == 0 || len(doc.ResourceSpans[0].ScopeSpans) == 0 ||
		len(doc.ResourceSpans[0].ScopeSpans[0].Spans) == 0 {
		return otlpSpan{}, false
	}
	span := doc.ResourceSpans[0].ScopeSpans[0].Spans[0]
	return span, span.SpanID != ""
}

// request is the span as an HTTP request; only a span with http.request.method is one.
func (s otlpSpan) request() (TraceHTTPRequest, bool) {
	var r TraceHTTPRequest
	isRequest := false
	for _, a := range s.Attributes {
		switch a.Key {
		case "http.request.method":
			if a.Value.StringValue != nil {
				r.Method, isRequest = *a.Value.StringValue, true
			}
		case "url.full":
			if a.Value.StringValue != nil {
				r.URL = s.stripQuery(*a.Value.StringValue)
			}
		case "http.response.status_code":
			r.Status = int(a.int())
		}
	}
	if !isRequest {
		return TraceHTTPRequest{}, false
	}
	start, end := s.unixNano(s.StartTimeUnixNano), s.unixNano(s.EndTimeUnixNano)
	if !start.IsZero() {
		r.StartDate = start.UTC()
		if !end.IsZero() {
			r.Duration = end.Sub(start).Milliseconds()
		}
	}
	return r, true
}

func (a otlpAttribute) int() int64 {
	raw := strings.Trim(string(bytes.TrimSpace(a.Value.IntValue)), `"`)
	if raw == "" && a.Value.StringValue != nil {
		raw = *a.Value.StringValue
	}
	n, _ := strconv.ParseInt(raw, 10, 64)
	return n
}

// unixNano is zero for an empty or invalid value.
func (otlpSpan) unixNano(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// stripQuery drops the query, fragment and user info, where a token may sit. An opaque URL
// ("user:token@host") is cut as one url.Parse refused, since its user info is not parsed.
func (s otlpSpan) stripQuery(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return s.stripUnparsed(raw)
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment, u.User = "", false, "", "", nil
	return u.String()
}

// stripUnparsed cuts a URL url.Parse refused at its query or fragment, and drops everything up to the
// last '@' of its authority (the text after "//", or from the start without it, up to the first '/').
func (s otlpSpan) stripUnparsed(raw string) string {
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	start := 0
	if i := strings.Index(raw, "//"); i >= 0 {
		start = i + 2
	}
	end := len(raw)
	if i := strings.IndexByte(raw[start:], '/'); i >= 0 {
		end = start + i
	}
	if at := strings.LastIndexByte(raw[start:end], '@'); at >= 0 {
		return raw[:start] + raw[start+at+1:]
	}
	return raw
}
