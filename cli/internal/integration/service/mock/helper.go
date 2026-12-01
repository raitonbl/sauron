package mock

import (
	"context"

	"github.com/stretchr/testify/mock"
)

// A mocked action returns the ctx set with Return, else the one it was given.
func nextContext(args mock.Arguments, ctx context.Context) context.Context {
	if next, ok := args.Get(0).(context.Context); ok {
		return next
	}
	return ctx
}
