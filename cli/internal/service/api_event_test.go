package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAudiences(t *testing.T) {
	// Act
	got := []Audience{AudienceAll, AudienceOverview, AudienceExecution}

	// Assert
	assert.Equal(t, []Audience{0, 1, 2}, got)
}
