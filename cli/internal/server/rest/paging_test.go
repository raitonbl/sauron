package rest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/cli/internal/usecase"
)

func TestPageQuery(t *testing.T) {
	type listQuery struct {
		pageQuery
	}
	tests := []struct {
		name       string
		query      string
		wantOffset int
		wantLimit  int
		wantFields []string
	}{
		{name: "no query is all", query: ""},
		{name: "offset and limit", query: "offset=20&limit=10", wantOffset: 20, wantLimit: 10},
		{name: "offset=0", query: "offset=0"},
		{name: "limit=0", query: "limit=0", wantFields: []string{"limit"}},
		{name: "limit=00", query: "limit=00", wantFields: []string{"limit"}},
		{name: "limit=-1", query: "limit=-1", wantFields: []string{"limit"}},
		{name: "offset=-1", query: "offset=-1", wantFields: []string{"offset"}},
		{name: "limit=x", query: "limit=x", wantFields: []string{"limit"}},
		{name: "offset=1.5", query: "offset=1.5", wantFields: []string{"offset"}},
		{name: "a 19-digit value", query: "limit=" + strings.Repeat("9", 19), wantFields: []string{"limit"}},
		{name: "both fields bad", query: "offset=-1&limit=0", wantFields: []string{"offset", "limit"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/?"+tt.query, nil)
			var got listQuery

			// Act
			err := queryBinding{newValidator()}.Bind(req, &got)

			// Assert
			if tt.wantFields != nil {
				e := requireUsecaseError(t, err)
				assert.Equal(t, usecase.CodeInvalidRequest, e.Code)
				fields := make([]string, 0, len(e.Detail))
				for _, d := range e.Detail {
					assert.Equal(t, usecase.CodeInvalidRequest, d.Code)
					fields = append(fields, d.Field)
				}
				assert.Equal(t, tt.wantFields, fields)
				return
			}
			require.NoError(t, err)
			offset, limit := got.bounds()
			assert.Equal(t, tt.wantOffset, offset)
			assert.Equal(t, tt.wantLimit, limit)
		})
	}
}

func TestRespondList(t *testing.T) {
	upper := func(_ *gin.Context, s string) any { return strings.ToUpper(s) }
	same := func(_ *gin.Context, s string) any { return s }
	unencodable := func(*gin.Context, string) any { return make(chan int) }
	tests := []struct {
		name        string
		page        *usecase.Page[string]
		view        func(*gin.Context, string) any
		wantStatus  int
		wantBody    string
		wantTotal   string
		wantResult  string
		wantEventID []string
		wantErr     bool
	}{
		{
			name: "a page", page: &usecase.Page[string]{Items: []string{"a", "b", "c"}, Total: 12, EventID: "01JE"}, view: same,
			wantStatus: http.StatusOK, wantBody: `["a","b","c"]`, wantTotal: "12", wantResult: "3", wantEventID: []string{"01JE"},
		},
		{
			name: "empty list is []", page: &usecase.Page[string]{}, view: same,
			wantStatus: http.StatusOK, wantBody: `[]`, wantTotal: "0", wantResult: "0",
		},
		{
			name: "the view is applied to each item", page: &usecase.Page[string]{Items: []string{"a", "b"}, Total: 2}, view: upper,
			wantStatus: http.StatusOK, wantBody: `["A","B"]`, wantTotal: "2", wantResult: "2",
		},
		{
			name: "an item JSON cannot hold writes nothing", page: &usecase.Page[string]{Items: []string{"a"}, Total: 1, EventID: "01JE"}, view: unencodable,
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			respond := respondList(tt.view)

			// Act
			err := respond(c, tt.page)

			// Assert
			if tt.wantErr {
				require.Error(t, err)
				assert.False(t, c.Writer.Written())
				assert.Empty(t, w.Header())
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantStatus, w.Code)
			assert.Equal(t, tt.wantBody, w.Body.String())
			assert.Equal(t, tt.wantTotal, w.Header().Get("X-Total-Count"))
			assert.Equal(t, tt.wantResult, w.Header().Get("X-Result-Count"))
			assert.Equal(t, tt.wantEventID, w.Header().Values("X-Event-Id"))
		})
	}
}
