package telemetry

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"
)

// writeOTLPJSONLines encodes each span, with its resource and scope, as one line of OTLP JSON
// and passes it to write; a span that does not encode is skipped and its error returned.
func writeOTLPJSONLines(spans []*tracepb.ResourceSpans, write func(s *tracepb.Span, line []byte) error) error {
	var errs []error
	for _, rs := range spans {
		for _, ss := range rs.GetScopeSpans() {
			for _, s := range ss.GetSpans() {
				line, err := otlpJSONLine(&tracepb.TracesData{ResourceSpans: []*tracepb.ResourceSpans{{
					Resource: rs.GetResource(), SchemaUrl: rs.GetSchemaUrl(),
					ScopeSpans: []*tracepb.ScopeSpans{{Scope: ss.GetScope(), SchemaUrl: ss.GetSchemaUrl(), Spans: []*tracepb.Span{s}}},
				}}})
				if err == nil {
					err = write(s, line)
				}
				if err != nil {
					errs = append(errs, err)
				}
			}
		}
	}
	return errors.Join(errs...)
}

var otlpIDFields = []string{"traceId", "spanId", "parentSpanId"}

// otlpJSONLine is data in OTLP's JSON encoding, which differs from protobuf's JSON mapping in
// two ways: ids are hex, not base64, and enums are numbers, not names.
func otlpJSONLine(data *tracepb.TracesData) ([]byte, error) {
	b, err := protojson.MarshalOptions{UseEnumNumbers: true}.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("telemetry: span: %w", err)
	}
	var tree any
	if err := json.Unmarshal(b, &tree); err != nil {
		return nil, fmt.Errorf("telemetry: span: %w", err)
	}
	idsToHex(tree)
	line, err := json.Marshal(tree)
	if err != nil {
		return nil, fmt.Errorf("telemetry: span: %w", err)
	}
	return append(line, '\n'), nil
}

func idsToHex(v any) {
	switch v := v.(type) {
	case map[string]any:
		for key, value := range v {
			if id, ok := value.(string); ok && slices.Contains(otlpIDFields, key) {
				b, _ := base64.StdEncoding.DecodeString(id) // protojson wrote it
				v[key] = hex.EncodeToString(b)
				continue
			}
			idsToHex(value)
		}
	case []any:
		for _, value := range v {
			idsToHex(value)
		}
	}
}
