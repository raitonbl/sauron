package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMonitorFunc(t *testing.T) {
	// Arrange
	var got []Event
	monitor := MonitorFunc(func(e Event) { got = append(got, e) })
	events := []Event{RunStarted{RunID: "r"}, ScenarioStarted{TraceID: "t"}, RunFinished{}}

	// Act
	for _, e := range events {
		monitor.Notify(e)
	}

	// Assert
	assert.Equal(t, events, got)
}
