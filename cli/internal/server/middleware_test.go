package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"

	"github.com/raitonbl/sauron/cli/internal/server/rest"
)

func TestRequestLogNeverHoldsTheToken(t *testing.T) {
	// Arrange
	core, logs := observer.New(zapcore.DebugLevel)
	engine := gin.New()
	engine.Use(requestLog(zap.New(core)))
	engine.NoRoute(func(c *gin.Context) { c.String(http.StatusOK, "ok") })

	// Act
	for _, target := range []string{"/?token=tok-unique", "/api/v1/info"} {
		engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, target, nil))
	}

	// Assert
	entries := logs.All()
	require.Len(t, entries, 2)
	for i, wantPath := range []string{"/", "/api/v1/info"} {
		fields := entries[i].ContextMap()
		assert.Equal(t, http.MethodGet, fields["method"])
		assert.Equal(t, wantPath, fields["path"])
		assert.EqualValues(t, http.StatusOK, fields["status"])
		assert.Contains(t, fields, "duration")
		text := entries[i].Message + fmt.Sprint(fields)
		assert.NotContains(t, text, "tok-unique")
		assert.NotContains(t, text, "token=")
	}
}

func TestRecoverer(t *testing.T) {
	tests := []struct {
		name       string
		handler    gin.HandlerFunc
		wantStatus int
		wantCode   string
		wantBody   string
	}{
		{
			name:       "a panic is a masked 500",
			handler:    func(*gin.Context) { panic("boom " + testSecret) },
			wantStatus: http.StatusInternalServerError,
			wantCode:   "INTERNAL",
			wantBody:   "***",
		},
		{
			name: "a panic after a write adds no second body",
			handler: func(c *gin.Context) {
				c.String(http.StatusOK, "partial")
				panic("boom " + testSecret)
			},
			wantStatus: http.StatusOK,
			wantBody:   "partial",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			core, logs := observer.New(zapcore.DebugLevel)
			engine := gin.New()
			engine.Use(rest.Errors(testMask), recoverer(zap.New(core), testMask))
			engine.GET("/", tt.handler)
			rec := httptest.NewRecorder()

			// Act
			engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			// Assert
			assert.Equal(t, tt.wantStatus, rec.Code)
			assert.Equal(t, tt.wantCode, codeOf(rec.Body.Bytes()))
			assert.Contains(t, rec.Body.String(), tt.wantBody)
			assert.NotContains(t, rec.Body.String(), testSecret)
			entries := logs.All()
			require.Len(t, entries, 1)
			text := fmt.Sprint(entries[0].ContextMap())
			assert.Contains(t, text, "***")
			assert.NotContains(t, text, testSecret)
		})
	}
}

func TestRecovererPassesErrAbortHandlerOn(t *testing.T) {
	// Arrange
	engine := gin.New()
	engine.Use(recoverer(zap.NewNop(), testMask))
	engine.GET("/", func(*gin.Context) { panic(http.ErrAbortHandler) })

	// Act
	serve := func() { engine.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil)) }

	// Assert
	assert.PanicsWithValue(t, http.ErrAbortHandler, serve)
}
