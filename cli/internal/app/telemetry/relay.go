package telemetry

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
)

// Relay takes spans another process recorded, in OTLP, and sends them on with this
// process's own.
type Relay func(ctx context.Context, spans []*tracepb.ResourceSpans) error

// errSpanID rejects a span whose trace or span ID is not of OTLP's size.
var errSpanID = errors.New("tracing: relayed span: malformed trace or span id")

// isRemoteFlag is OTLP's SPAN_FLAGS_CONTEXT_IS_REMOTE_MASK: the parent is another
// process's.
const isRemoteFlag = 0x200

// relayInto hands each relayed span to p as if it had ended here.
func relayInto(p sdktrace.SpanProcessor) Relay {
	return func(_ context.Context, spans []*tracepb.ResourceSpans) error {
		var errs []error
		for _, rs := range spans {
			res := toResource(rs)
			for _, ss := range rs.GetScopeSpans() {
				scope := toScope(ss)
				for _, s := range ss.GetSpans() {
					stub, err := toStub(s, res, scope)
					if err != nil {
						errs = append(errs, err)
						continue
					}
					p.OnEnd(stub.Snapshot())
				}
			}
		}
		return errors.Join(errs...)
	}
}

func toResource(rs *tracepb.ResourceSpans) *resource.Resource {
	return resource.NewWithAttributes(rs.GetSchemaUrl(), toAttributes(rs.GetResource().GetAttributes())...)
}

func toScope(ss *tracepb.ScopeSpans) instrumentation.Scope {
	attrs := toAttributes(ss.GetScope().GetAttributes())
	return instrumentation.Scope{
		Name:       ss.GetScope().GetName(),
		Version:    ss.GetScope().GetVersion(),
		SchemaURL:  ss.GetSchemaUrl(),
		Attributes: attribute.NewSet(attrs...),
	}
}

func toStub(s *tracepb.Span, res *resource.Resource, scope instrumentation.Scope) (tracetest.SpanStub, error) {
	// Only sampled spans are exported, so a relayed one was sampled whatever its flags say.
	sc, err := spanContext(s.GetTraceId(), s.GetSpanId(), s.GetFlags()|uint32(trace.FlagsSampled), s.GetTraceState(), false)
	if err != nil {
		return tracetest.SpanStub{}, err
	}
	var parent trace.SpanContext
	if len(s.GetParentSpanId()) > 0 {
		if parent, err = spanContext(s.GetTraceId(), s.GetParentSpanId(), s.GetFlags(), "", s.GetFlags()&isRemoteFlag != 0); err != nil {
			return tracetest.SpanStub{}, err
		}
	}
	return tracetest.SpanStub{
		Name:                 s.GetName(),
		SpanContext:          sc,
		Parent:               parent,
		SpanKind:             trace.SpanKind(s.GetKind()), // OTLP and the API number the kinds alike
		StartTime:            toTime(s.GetStartTimeUnixNano()),
		EndTime:              toTime(s.GetEndTimeUnixNano()),
		Attributes:           toAttributes(s.GetAttributes()),
		Events:               toEvents(s.GetEvents()),
		Links:                toLinks(s),
		Status:               toStatus(s.GetStatus()),
		DroppedAttributes:    int(s.GetDroppedAttributesCount()),
		DroppedEvents:        int(s.GetDroppedEventsCount()),
		DroppedLinks:         int(s.GetDroppedLinksCount()),
		Resource:             res,
		InstrumentationScope: scope,
	}, nil
}

func spanContext(traceID, spanID []byte, flags uint32, state string, remote bool) (trace.SpanContext, error) {
	var tid trace.TraceID
	var sid trace.SpanID
	if len(traceID) != len(tid) || len(spanID) != len(sid) {
		return trace.SpanContext{}, errSpanID
	}
	copy(tid[:], traceID)
	copy(sid[:], spanID)
	ts, err := trace.ParseTraceState(state)
	if err != nil {
		return trace.SpanContext{}, fmt.Errorf("tracing: relayed span: %w", err)
	}
	return trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: tid, SpanID: sid, TraceFlags: trace.TraceFlags(flags & 0xff), TraceState: ts, Remote: remote,
	}), nil
}

func toTime(ns uint64) time.Time {
	return time.Unix(0, int64(ns)) //nolint:gosec // OTLP times fit in int64 until 2262
}

func toEvents(in []*tracepb.Span_Event) []sdktrace.Event {
	out := make([]sdktrace.Event, 0, len(in))
	for _, e := range in {
		out = append(out, sdktrace.Event{
			Name:                  e.GetName(),
			Attributes:            toAttributes(e.GetAttributes()),
			DroppedAttributeCount: int(e.GetDroppedAttributesCount()),
			Time:                  toTime(e.GetTimeUnixNano()),
		})
	}
	return out
}

func toLinks(s *tracepb.Span) []sdktrace.Link {
	out := make([]sdktrace.Link, 0, len(s.GetLinks()))
	for _, l := range s.GetLinks() {
		sc, err := spanContext(l.GetTraceId(), l.GetSpanId(), l.GetFlags(), l.GetTraceState(), l.GetFlags()&isRemoteFlag != 0)
		if err != nil {
			continue // a link to a malformed context points nowhere
		}
		out = append(out, sdktrace.Link{
			SpanContext:           sc,
			Attributes:            toAttributes(l.GetAttributes()),
			DroppedAttributeCount: int(l.GetDroppedAttributesCount()),
		})
	}
	return out
}

// toStatus maps OTLP's codes (unset 0, ok 1, error 2) onto the API's (unset 0, error 1,
// ok 2).
func toStatus(s *tracepb.Status) sdktrace.Status {
	switch s.GetCode() {
	case tracepb.Status_STATUS_CODE_OK:
		return sdktrace.Status{Code: codes.Ok}
	case tracepb.Status_STATUS_CODE_ERROR:
		return sdktrace.Status{Code: codes.Error, Description: s.GetMessage()}
	default:
		return sdktrace.Status{Code: codes.Unset}
	}
}

func toAttributes(in []*commonpb.KeyValue) []attribute.KeyValue {
	out := make([]attribute.KeyValue, 0, len(in))
	for _, kv := range in {
		out = append(out, toAttribute(kv.GetKey(), kv.GetValue()))
	}
	return out
}

// toAttribute keeps the scalar types and homogeneous arrays; a map, bytes or a mixed
// array, which attributes cannot hold, becomes a string.
func toAttribute(key string, v *commonpb.AnyValue) attribute.KeyValue {
	switch v := v.GetValue().(type) {
	case *commonpb.AnyValue_StringValue:
		return attribute.String(key, v.StringValue)
	case *commonpb.AnyValue_BoolValue:
		return attribute.Bool(key, v.BoolValue)
	case *commonpb.AnyValue_IntValue:
		return attribute.Int64(key, v.IntValue)
	case *commonpb.AnyValue_DoubleValue:
		return attribute.Float64(key, v.DoubleValue)
	case *commonpb.AnyValue_ArrayValue:
		return toArrayAttribute(key, v.ArrayValue.GetValues())
	case *commonpb.AnyValue_BytesValue:
		return attribute.String(key, base64.StdEncoding.EncodeToString(v.BytesValue))
	case *commonpb.AnyValue_KvlistValue:
		return attribute.String(key, fmt.Sprint(v.KvlistValue.GetValues()))
	default:
		return attribute.String(key, "")
	}
}

func toArrayAttribute(key string, values []*commonpb.AnyValue) attribute.KeyValue {
	strs, ints, floats, bools := []string{}, []int64{}, []float64{}, []bool{}
	for _, v := range values {
		switch v := v.GetValue().(type) {
		case *commonpb.AnyValue_StringValue:
			strs = append(strs, v.StringValue)
		case *commonpb.AnyValue_IntValue:
			ints = append(ints, v.IntValue)
		case *commonpb.AnyValue_DoubleValue:
			floats = append(floats, v.DoubleValue)
		case *commonpb.AnyValue_BoolValue:
			bools = append(bools, v.BoolValue)
		}
	}
	switch len(values) {
	case len(strs):
		return attribute.StringSlice(key, strs)
	case len(ints):
		return attribute.Int64Slice(key, ints)
	case len(floats):
		return attribute.Float64Slice(key, floats)
	case len(bools):
		return attribute.BoolSlice(key, bools)
	default:
		return attribute.String(key, fmt.Sprint(values))
	}
}
