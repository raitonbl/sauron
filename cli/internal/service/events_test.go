package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMonitorFunc(t *testing.T) {
	// Arrange
	var got []Event
	monitor := MonitorFunc(func(e Event) { got = append(got, e) })
	events := []Event{RunStartedEvent{RunID: "r"}, ScenarioStartedEvent{TraceID: "t"}, RunFinishedEvent{}}

	// Act
	for _, e := range events {
		monitor.Notify(e)
	}

	// Assert
	assert.Equal(t, events, got)
}

func TestNewEventsAreEvents(t *testing.T) {
	// Arrange, Act
	events := []Event{GroupStartedEvent{}, GroupFinishedEvent{}, FeatureStartedEvent{}, FeatureFinishedEvent{}}

	// Assert
	assert.Len(t, events, 4)
}
