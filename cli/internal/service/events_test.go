package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewEventsAreEvents(t *testing.T) {
	// Arrange, Act
	events := []Event{GroupStartedEvent{}, GroupFinishedEvent{}, FeatureStartedEvent{}, FeatureFinishedEvent{}}

	// Assert
	assert.Len(t, events, 4)
}
