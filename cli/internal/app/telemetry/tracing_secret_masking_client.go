package telemetry

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// urlAttribute is where otelhttp records a request's URL, signed query included.
const urlAttribute = "url.full"

// secretMaskingTraceClient uploads copies of the spans without a URL's query and with mask's
// secrets masked in every text a span holds: its name, its status message, and its own, its
// events' (an exception's message among them) and its links' attributes, arrays and lists
// included, with each event's name. A number whose text holds a secret becomes its masked text.
type secretMaskingTraceClient struct {
	otlptrace.Client
	mask *config.SecretMask
}

func newSecretMaskingTraceClient(next otlptrace.Client, mask *config.SecretMask) secretMaskingTraceClient {
	return secretMaskingTraceClient{Client: next, mask: mask}
}

func (c secretMaskingTraceClient) UploadTraces(ctx context.Context, spans []*tracepb.ResourceSpans) error {
	masked := make([]*tracepb.ResourceSpans, 0, len(spans))
	for _, rs := range spans {
		rs = proto.CloneOf(rs)
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				c.maskSpan(s)
			}
		}
		masked = append(masked, rs)
	}
	if err := c.Client.UploadTraces(ctx, masked); err != nil {
		return fmt.Errorf("telemetry: %w", err)
	}
	return nil
}

func (c secretMaskingTraceClient) maskSpan(s *tracepb.Span) {
	s.Name = c.mask.Mask(s.GetName())
	c.maskAttributes(s.GetAttributes())
	for _, e := range s.GetEvents() {
		e.Name = c.mask.Mask(e.GetName())
		c.maskAttributes(e.GetAttributes())
	}
	for _, l := range s.GetLinks() {
		c.maskAttributes(l.GetAttributes())
	}
	if status := s.GetStatus(); status != nil {
		status.Message = c.mask.Mask(status.GetMessage())
	}
}

func (c secretMaskingTraceClient) maskAttributes(kvs []*commonpb.KeyValue) {
	for _, kv := range kvs {
		if v, ok := kv.GetValue().GetValue().(*commonpb.AnyValue_StringValue); ok && kv.GetKey() == urlAttribute {
			v.StringValue, _, _ = strings.Cut(v.StringValue, "?")
		}
		c.maskValue(kv.GetValue())
	}
}

func (c secretMaskingTraceClient) maskValue(value *commonpb.AnyValue) {
	var text string
	switch v := value.GetValue().(type) {
	case *commonpb.AnyValue_StringValue:
		v.StringValue = c.mask.Mask(v.StringValue)
		return
	case *commonpb.AnyValue_ArrayValue:
		for _, item := range v.ArrayValue.GetValues() {
			c.maskValue(item)
		}
		return
	case *commonpb.AnyValue_KvlistValue:
		c.maskAttributes(v.KvlistValue.GetValues())
		return
	case *commonpb.AnyValue_IntValue:
		text = strconv.FormatInt(v.IntValue, 10)
	case *commonpb.AnyValue_DoubleValue:
		text = strconv.FormatFloat(v.DoubleValue, 'f', -1, 64)
	default:
		return
	}
	if masked := c.mask.Mask(text); masked != text {
		value.Value = &commonpb.AnyValue_StringValue{StringValue: masked}
	}
}
