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

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
)

// Bounds the walk from a request to its step, which also ends a cycle.
const maxParentHops = 64

type ReadScenarioTraceRequest struct{ ExecutionID, ScenarioID string }

type Trace struct {
	TraceID        string      `json:"traceId,omitempty"`
	StartDate      time.Time   `json:"startDate,omitzero"`
	DurationMillis int64       `json:"duration,omitzero"`
	Step           []TraceStep `json:"step,omitempty"`
	// The requests under no step.
	Request []TraceHTTPRequest `json:"request,omitempty"`
}

type TraceStep struct {
	Index          int                `json:"index"`
	Keyword        string             `json:"keyword,omitempty"`
	Text           string             `json:"text,omitempty"`
	State          string             `json:"state,omitempty"`
	StartDate      time.Time          `json:"startDate,omitzero"`
	DurationMillis int64              `json:"duration,omitzero"`
	Request        []TraceHTTPRequest `json:"request,omitempty"`
}

type TraceHTTPRequest struct {
	Method         string    `json:"method,omitempty"`
	URL            string    `json:"url,omitempty"`
	Status         int       `json:"status,omitzero"`
	StartDate      time.Time `json:"startDate,omitzero"`
	DurationMillis int64     `json:"duration"`
}

type ReadScenarioTraceResult = Trace

type readScenarioTraceUseCase struct {
	executions service.ExecutionService
}

func newReadScenarioTraceUseCase(executions service.ExecutionService) appusecase.UseCase[ReadScenarioTraceRequest, *ReadScenarioTraceResult] {
	return &readScenarioTraceUseCase{executions: executions}
}

func (u *readScenarioTraceUseCase) Execute(ctx context.Context, req ReadScenarioTraceRequest) (*ReadScenarioTraceResult, error) {
	parent := map[string]string{}
	type located struct {
		parentSpanID string
		request      TraceHTTPRequest
	}
	var requests []located
	scenario, err := eachScenarioReportLine(ctx, u.executions, req.ExecutionID, req.ScenarioID, "traces.jsonl", func(line []byte) {
		span, ok := u.decodeSpan(line)
		if !ok {
			return
		}
		parent[span.SpanID] = span.ParentSpanID
		if r, ok := span.httpRequest(); ok {
			requests = append(requests, located{parentSpanID: span.ParentSpanID, request: r})
		}
	})
	if err != nil {
		return nil, err
	}
	trace, stepOfSpan := u.traceSkeletonOf(scenario)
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

// The map gives each step span's position in Trace.Step.
func (u *readScenarioTraceUseCase) traceSkeletonOf(s model.ScenarioState) (*Trace, map[string]int) {
	trace := &Trace{TraceID: s.TraceID, StartDate: s.StartDate.UTC(), DurationMillis: s.Duration.Milliseconds()}
	stepOfSpan := map[string]int{}
	for _, step := range s.Steps {
		if step.State == "" {
			continue
		}
		if step.SpanID != "" {
			stepOfSpan[step.SpanID] = len(trace.Step)
		}
		trace.Step = append(trace.Step, TraceStep{
			Index:          step.Index,
			Keyword:        step.Keyword,
			Text:           step.Text,
			State:          string(step.State),
			StartDate:      step.StartDate.UTC(),
			DurationMillis: step.Duration.Milliseconds(),
		})
	}
	return trace, stepOfSpan
}

// Walks up from spanID to the first step's span; an ancestor not written yet ends the walk.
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
		// A decimal string in OTLP JSON; a number is accepted too.
		IntValue json.RawMessage `json:"intValue"`
	} `json:"value"`
}

// Reads the one span at resourceSpans[0].scopeSpans[0].spans[0].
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

// Only a span with http.request.method is an HTTP request.
func (s otlpSpan) httpRequest() (TraceHTTPRequest, bool) {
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
				r.URL = s.stripURLSecrets(*a.Value.StringValue)
			}
		case "http.response.status_code":
			r.Status = int(a.int())
		}
	}
	if !isRequest {
		return TraceHTTPRequest{}, false
	}
	start, end := s.parseUnixNano(s.StartTimeUnixNano), s.parseUnixNano(s.EndTimeUnixNano)
	if !start.IsZero() {
		r.StartDate = start.UTC()
		if !end.IsZero() {
			r.DurationMillis = end.Sub(start).Milliseconds()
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

func (otlpSpan) parseUnixNano(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// Drops the query, fragment and user info, where a token may sit. An opaque URL
// ("user:token@host") is cut as one url.Parse refused, since its user info is not parsed.
func (s otlpSpan) stripURLSecrets(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" {
		return s.stripUnparsedURLSecrets(raw)
	}
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment, u.User = "", false, "", "", nil
	return u.String()
}

// Cuts a URL url.Parse refused at its query or fragment, and drops everything up to the
// last '@' of its authority (the text after "//", or from the start without it, up to the first '/').
func (s otlpSpan) stripUnparsedURLSecrets(raw string) string {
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
