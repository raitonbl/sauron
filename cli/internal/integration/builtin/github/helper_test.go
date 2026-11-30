package github

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
)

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
			f := newMockedGitHub(t)
			f.on("GET", "", tt.status, notFound)

			// Act
			_, resp, err := f.client.Repositories.Get(t.Context(), testOwner, testName)

			// Assert
			assert.Equal(t, tt.want, isNotFound(resp, err))
		})
	}
}
