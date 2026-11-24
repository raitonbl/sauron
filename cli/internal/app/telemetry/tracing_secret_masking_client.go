package telemetry

import (
	"context"
	"fmt"
	"strings"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

// urlAttribute is where otelhttp records a request's URL, signed query included.
const urlAttribute = "url.full"

// secretMaskingTraceClient uploads copies of the spans without a URL's query and with the
// configuration's secrets masked in their string attributes, their events' (an exception's
// message among them) and their status message.
type secretMaskingTraceClient struct {
	otlptrace.Client
	mask config.SecretMask
}

func newSecretMaskingTraceClient(next otlptrace.Client, mask config.SecretMask) secretMaskingTraceClient {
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
	c.maskAttributes(s.GetAttributes())
	for _, e := range s.GetEvents() {
		c.maskAttributes(e.GetAttributes())
	}
	if status := s.GetStatus(); status != nil {
		status.Message = c.mask.Mask(status.GetMessage())
	}
}

func (c secretMaskingTraceClient) maskAttributes(kvs []*commonpb.KeyValue) {
	for _, kv := range kvs {
		v, ok := kv.GetValue().GetValue().(*commonpb.AnyValue_StringValue)
		if !ok {
			continue
		}
		if kv.GetKey() == urlAttribute {
			v.StringValue, _, _ = strings.Cut(v.StringValue, "?")
		}
		v.StringValue = c.mask.Mask(v.StringValue)
	}
}
