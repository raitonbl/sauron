package github

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestContracts(t *testing.T) {
	// Arrange
	client := newMockedGitHub(t).client

	// Act
	r, c := NewRepository(client, openState(t)), NewCI(client, client.Client(), openState(t))

	// Assert
	assert.Implements(t, (*service.Repository)(nil), r)
	assert.NotImplements(t, (*service.GitEngine)(nil), r, "a repository alone has no CI")
	assert.Implements(t, (*service.GitEngine)(nil), c)
	assert.NotImplements(t, (*service.MergeRequestStarter)(nil), c, "GitHub starts no run on a pull request")
}
