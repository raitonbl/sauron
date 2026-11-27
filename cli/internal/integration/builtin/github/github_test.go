package github

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/delfimarime/sauron/cli/internal/integration/service"
)

func TestContracts(t *testing.T) {
	// Arrange
	client := newFake(t).client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, client.Client(), openState(t))

	// Assert
	assert.Implements(t, (*service.Repository)(nil), r)
	assert.NotImplements(t, (*service.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*service.GitEngine)(nil), c)
	assert.NotImplements(t, (*service.MergeRequestStarter)(nil), c, "GitHub starts no run on a pull request")
}

func TestIsNotFound(t *testing.T) {
	tests := []struct {
		name   string
		status int
		want   bool
	}{
		{"not found", http.StatusNotFound, true},
		{"forbidden", http.StatusForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFake(t)
			f.on("GET", "", tt.status, notFound)

			// Act
			_, resp, err := f.client.Repositories.Get(t.Context(), testOwner, testName)

			// Assert
			assert.Equal(t, tt.want, isNotFound(resp, err))
		})
	}
}
