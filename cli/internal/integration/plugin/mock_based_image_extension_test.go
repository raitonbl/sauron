package plugin

import (
	"context"

	"github.com/stretchr/testify/mock"

	"github.com/raitonbl/sauron/plugin-sdk/extension"
)

// The operation's response may be a function of the request.
type MockBasedImageExtension struct {
	mock.Mock
}

func (r *MockBasedImageExtension) Close() error {
	return r.Called().Error(0)
}

func (r *MockBasedImageExtension) ImageShouldExist(ctx context.Context, req extension.Request) (extension.Response, error) {
	args := r.Called(ctx, req)
	if f, ok := args.Get(0).(func(extension.Request) extension.Response); ok {
		return f(req), args.Error(1)
	}
	resp, _ := args.Get(0).(extension.Response)
	return resp, args.Error(1)
}
