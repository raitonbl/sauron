package telemetry

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/delfimarime/sauron/cli/internal/app/config"
)

const maskedToken = "glpat-s3cr3t-token"

var errCollector = errors.New("otlp: 503 Service Unavailable")

// spanOf is one span in OTLP, its other fields set by fill.
func spanOf(fill func(s *tracepb.Span)) []*tracepb.ResourceSpans {
	s := &tracepb.Span{TraceId: relayTraceID, SpanId: relaySpanID, Name: "GET"}
	fill(s)
	return relayed(s)
}

func stringAttr(key, value string) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: key, Value: str(value)}
}

func intAttr(key string, value int64) *commonpb.KeyValue {
	return &commonpb.KeyValue{Key: key, Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: value}}}
}

func TestSecretMaskingTraceClient(t *testing.T) {
	tests := []struct {
		name      string
		spans     []*tracepb.ResourceSpans
		uploadErr error
		want      []*tracepb.ResourceSpans
		wantErr   error
	}{
		{
			name: "a URL's query is dropped, its path kept",
			spans: spanOf(func(s *tracepb.Span) {
				s.Attributes = []*commonpb.KeyValue{
					stringAttr("url.full", "https://gitlab.local/api/v4/projects/1/jobs/2/artifacts?X-Amz-Signature=abc&X-Amz-Credential=key"),
					stringAttr("http.request.method", "GET"),
				}
			}),
			want: spanOf(func(s *tracepb.Span) {
				s.Attributes = []*commonpb.KeyValue{
					stringAttr("url.full", "https://gitlab.local/api/v4/projects/1/jobs/2/artifacts"),
					stringAttr("http.request.method", "GET"),
				}
			}),
		},
		{
			name: "a known secret in the status message is masked",
			spans: spanOf(func(s *tracepb.Span) {
				s.Status = &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR, Message: "gitlab: 401 for token " + maskedToken}
			}),
			want: spanOf(func(s *tracepb.Span) {
				s.Status = &tracepb.Status{Code: tracepb.Status_STATUS_CODE_ERROR, Message: "gitlab: 401 for token ***"}
			}),
		},
		{
			name: "a known secret in an exception's message is masked",
			spans: spanOf(func(s *tracepb.Span) {
				s.Events = []*tracepb.Span_Event{{Name: "exception", Attributes: []*commonpb.KeyValue{
					stringAttr("exception.type", "*errors.errorString"),
					stringAttr("exception.message", "clone https://oauth2:"+maskedToken+"@gitlab.local/x.git: refused"),
				}}}
			}),
			want: spanOf(func(s *tracepb.Span) {
				s.Events = []*tracepb.Span_Event{{Name: "exception", Attributes: []*commonpb.KeyValue{
					stringAttr("exception.type", "*errors.errorString"),
					stringAttr("exception.message", "clone https://oauth2:***@gitlab.local/x.git: refused"),
				}}}
			}),
		},
		{
			name: "a span with nothing secret passes as it is",
			spans: spanOf(func(s *tracepb.Span) {
				s.Attributes = []*commonpb.KeyValue{stringAttr("sauron.step", "Given a tag is pushed"), intAttr("http.response.status_code", 200)}
			}),
			want: spanOf(func(s *tracepb.Span) {
				s.Attributes = []*commonpb.KeyValue{stringAttr("sauron.step", "Given a tag is pushed"), intAttr("http.response.status_code", 200)}
			}),
		},
		{
			name:      "the next client's failure is the upload's",
			spans:     spanOf(func(*tracepb.Span) {}),
			uploadErr: errCollector,
			want:      spanOf(func(*tracepb.Span) {}),
			wantErr:   errCollector,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var got []*tracepb.ResourceSpans
			next := &MockBasedClient{}
			next.On("Start", mock.Anything).Return(nil).Once()
			next.On("UploadTraces", mock.Anything, mock.Anything).Run(func(args mock.Arguments) {
				got = args.Get(1).([]*tracepb.ResourceSpans)
			}).Return(tt.uploadErr).Once()
			next.On("Stop", mock.Anything).Return(nil).Once()
			client := newSecretMaskingTraceClient(next, config.NewSecretMask(config.Configuration{Repository: config.Repository{Token: maskedToken}}))
			require.NoError(t, client.Start(t.Context()))

			// Act
			err := client.UploadTraces(t.Context(), tt.spans)

			// Assert
			require.NoError(t, client.Stop(t.Context()))
			next.AssertExpectations(t)
			assert.JSONEq(t, otlpJSON(t, tt.want), otlpJSON(t, got))
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
		})
	}
}

func otlpJSON(t *testing.T, spans []*tracepb.ResourceSpans) string {
	t.Helper()
	b, err := protojson.Marshal(&tracepb.TracesData{ResourceSpans: spans})
	require.NoError(t, err)
	return string(b)
}
