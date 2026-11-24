package argo

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"
)

type MockBasedClient struct {
	mock.Mock
}

func (m *MockBasedClient) Templates(ctx context.Context) ([]string, error) {
	args := m.Called(ctx)
	names, _ := args.Get(0).([]string)
	return names, args.Error(1)
}

func (m *MockBasedClient) Submit(ctx context.Context, template string, parameters []string) (*Workflow, error) {
	args := m.Called(ctx, template, parameters)
	wf, _ := args.Get(0).(*Workflow)
	return wf, args.Error(1)
}

func (m *MockBasedClient) Workflow(ctx context.Context, name string) (*Workflow, error) {
	args := m.Called(ctx, name)
	wf, _ := args.Get(0).(*Workflow)
	return wf, args.Error(1)
}

// Log writes the string it returns to w.
func (m *MockBasedClient) Log(ctx context.Context, workflow, pod string, w io.Writer) error {
	args := m.Called(ctx, workflow, pod, w)
	if _, err := io.WriteString(w, args.String(0)); err != nil {
		return err
	}
	return args.Error(1)
}

func (m *MockBasedClient) SetOutputs(ctx context.Context, workflow, node string, outputs map[string]string) error {
	return m.Called(ctx, workflow, node, outputs).Error(0)
}

func (m *MockBasedClient) Resume(ctx context.Context, workflow, node string) error {
	return m.Called(ctx, workflow, node).Error(0)
}

func (m *MockBasedClient) Stop(ctx context.Context, workflow string) error {
	return m.Called(ctx, workflow).Error(0)
}
