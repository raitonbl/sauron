package cmd

import (
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
)

func TestStatusFields(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)
	var info client.Info
	info.Repository.Kind = "gitlab"
	info.Engine.Name, info.Engine.Kind = "gitlab-ci", "gitlab"
	info.StartDate = now.Add(-(3*24 + 4) * time.Hour)
	executions := []client.Item[client.Execution]{
		{Value: client.Execution{State: "RUNNING", ScenarioCount: map[string]int{"RUNNING": 2, "PASSED": 5}}},
		{Value: client.Execution{State: "PENDING", ScenarioCount: map[string]int{"PENDING": 4}}},
		{Value: client.Execution{State: "COMPLETE", ScenarioCount: map[string]int{"PASSED": 9}}},
	}

	// Act
	got := statusFields("http://127.0.0.1:7878", info, 3, executions, now)

	// Assert
	assert.Equal(t, []components.Field{
		{Label: "Server", Value: "http://127.0.0.1:7878, up 3d4h"},
		{Label: "Repository", Value: "gitlab"},
		{Label: "Engine", Value: "gitlab-ci (gitlab)"},
		{Label: "Projects", Value: "3"},
		{Label: "Running", Value: "2 executions, 2 scenarios"},
	}, got)
}

func TestStatusOfAServerWithNoStartDate(t *testing.T) {
	// Act
	got := statusFields("http://127.0.0.1:7878", client.Info{}, 0, nil, time.Now())

	// Assert
	assert.Equal(t, "http://127.0.0.1:7878", got[0].Value, "a server older than 2.0 sends no start: no uptime is made up")
	assert.Equal(t, "0 executions, 0 scenarios", got[4].Value)
}

func TestUptime(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{d: 41 * time.Second, want: "41s"},
		{d: 4*time.Hour + 12*time.Minute, want: "4h12m"},
		{d: 24 * time.Hour, want: "1d0h"},
		{d: 75 * time.Hour, want: "3d3h"},
		{d: -time.Minute, want: "0s"},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(int(tt.d.Seconds())), func(t *testing.T) {
			assert.Equal(t, tt.want, uptime(tt.d))
		})
	}
}
