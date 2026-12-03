package model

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

func TestExecutionChangeKinds(t *testing.T) {
	// Act
	got := []ExecutionChangeKind{
		ExecutionCreated, ExecutionStateChanged, ExecutionCountsChanged,
		ExecutionDeleted, ScenarioStateChanged, ScenarioAttributeChanged,
	}

	// Assert
	assert.Equal(t, []ExecutionChangeKind{1, 2, 3, 4, 5, 6}, got)
}
