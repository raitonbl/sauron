package image

import (
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/stretchr/testify/mock"
)

type MockBasedKeychain struct {
	mock.Mock
}

func (m *MockBasedKeychain) Resolve(target authn.Resource) (authn.Authenticator, error) {
	args := m.Called(target)
	authenticator, _ := args.Get(0).(authn.Authenticator)
	return authenticator, args.Error(1)
}
