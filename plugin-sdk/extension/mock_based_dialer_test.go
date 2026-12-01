package extension

import (
	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"
)

// MockBasedDialer is a testify mock of a dialer.
type MockBasedDialer struct {
	mock.Mock
}

func (m *MockBasedDialer) Dial(id uint32) (*grpc.ClientConn, error) {
	args := m.Called(id)
	conn, _ := args.Get(0).(*grpc.ClientConn)
	return conn, args.Error(1)
}
