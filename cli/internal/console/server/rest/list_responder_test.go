package rest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func TestRespondList(t *testing.T) {
	upper := func(_ *gin.Context, s string) any { return strings.ToUpper(s) }
	same := func(_ *gin.Context, s string) any { return s }
	unencodable := func(*gin.Context, string) any { return make(chan int) }
	tests := []struct {
		name        string
		page        *appusecase.Page[string]
		view        func(*gin.Context, string) any
		wantStatus  int
		wantBody    string
		wantTotal   string
		wantResult  string
		wantEventID []string
		wantErr     bool
	}{
		{
			name: "a page", page: &appusecase.Page[string]{Items: []string{"a", "b", "c"}, Total: 12, EventID: "01JE"}, view: same,
			wantStatus: http.StatusOK, wantBody: `["a","b","c"]`, wantTotal: "12", wantResult: "3", wantEventID: []string{"01JE"},
		},
		{
			name: "empty list is []", page: &appusecase.Page[string]{}, view: same,
			wantStatus: http.StatusOK, wantBody: `[]`, wantTotal: "0", wantResult: "0",
		},
		{
			name: "the view is applied to each item", page: &appusecase.Page[string]{Items: []string{"a", "b"}, Total: 2}, view: upper,
			wantStatus: http.StatusOK, wantBody: `["A","B"]`, wantTotal: "2", wantResult: "2",
		},
		{
			name: "an item JSON cannot hold writes nothing", page: &appusecase.Page[string]{Items: []string{"a"}, Total: 1, EventID: "01JE"}, view: unencodable,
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
