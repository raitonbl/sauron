package gitlab

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	builtinmock "github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/mock"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestContracts(t *testing.T) {
	// Arrange
	client := newMockedGitLab(t).client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, openState(t))

	// Assert
	assert.Implements(t, (*service.Repository)(nil), r)
	assert.NotImplements(t, (*service.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*service.GitEngine)(nil), c)
	assert.Implements(t, (*service.MergeRequestStarter)(nil), c)
}

func TestNewRepositoryGivesEachValueItsOwnState(t *testing.T) {
	// Arrange
	client := newMockedGitLab(t).client

	// Act
	a, b := NewRepository(client, openState(t)), NewRepository(client, openState(t))

	// Assert
	require.NotNil(t, a.state)
	assert.NotSame(t, a.state, b.state)
}

func TestNewTokenSafeHTTPClient(t *testing.T) {
	tests := []struct {
		name       string
		policy     func(*http.Request, []*http.Request) error
		wantStatus int
		wantMsg    string
	}{
		{name: "the client's own policy still decides", policy: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, wantStatus: http.StatusFound},
		{name: "without one, Go's limit applies", wantMsg: "gitlab: stopped after 10 redirects"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			rt := &builtinmock.MockBasedRoundTripper{}
			rt.Test(t)
			rt.On("RoundTrip", mock.Anything).Return(response(http.StatusFound, http.Header{"Location": {"/again"}}, ""))
			hc := NewTokenSafeHTTPClient(&http.Client{Transport: rt, CheckRedirect: tt.policy})
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://gitlab.test/api/v4/x", nil)
			require.NoError(t, err)

			// Act
			resp, err := hc.Do(req)

			// Assert
			if tt.wantMsg != "" {
				assert.ErrorContains(t, err, tt.wantMsg)
				return
			}
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}
