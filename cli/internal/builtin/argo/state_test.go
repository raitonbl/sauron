package argo

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStateResources(t *testing.T) {
	// Arrange
	s := &State{}
	s.withResource(Resource{Kind: KindWorkflow, Name: "a"})
	s.withResource(Resource{Kind: KindWorkflow, Name: "b"})

	// Act
	got := s.Resources()
	got[0] = Resource{}

	// Assert
	assert.Equal(t, []Resource{{Kind: KindWorkflow, Name: "a"}, {Kind: KindWorkflow, Name: "b"}}, s.Resources(), "in order, and a copy")
}

func TestResourceRemovable(t *testing.T) {
	// Arrange
	r := Resource{Kind: KindWorkflow, Name: testWorkflow}

	// Act
	got := r.Removable()

	// Assert
	assert.True(t, got)
}
