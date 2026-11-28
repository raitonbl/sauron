package server

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/raitonbl/sauron/cli/internal/server/rest"
)

// requestLog logs the path alone: the printed URL's query holds the session token.
func requestLog(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Debug("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("duration", time.Since(start)),
		)
	}
}

// recoverer turns a panic into a masked 500. http.ErrAbortHandler is the standard library's way to
// drop a connection, so it is passed on.
func recoverer(log *zap.Logger, mask rest.Mask) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			if err, ok := r.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				panic(r)
			}
			err := fmt.Errorf("panic: %v", r)
			log.Error("request panicked", zap.String("path", c.Request.URL.Path), zap.String("error", mask(err.Error())))
			if c.Writer.Written() {
				c.Abort()
				return
			}
			rest.Abort(c, mask, err)
		}()
		c.Next()
	}
}
