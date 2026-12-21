package components

import (
	"encoding/json/jsontext"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDuration(t *testing.T) {
	tests := []struct {
		d    time.Duration
		want string
	}{
		{d: 41*time.Second + 400*time.Millisecond, want: "41s"},
		{d: 14*time.Minute + 32*time.Second, want: "14m32s"},
		{d: 2*time.Hour + 3*time.Minute + 59*time.Second, want: "2h3m"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.Equal(t, tt.want, Duration(tt.d))
		})
	}
}

func TestAge(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		ago  time.Duration
		want string
	}{
		{ago: 41 * time.Second, want: "41s"},
		{ago: 14 * time.Minute, want: "14m"},
		{ago: 3 * time.Hour, want: "3h"},
		{ago: 50 * time.Hour, want: "2d"},
		{ago: -time.Minute, want: "0s"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			assert.Equal(t, tt.want, Age(now.Add(-tt.ago), now))
		})
	}
}

func TestElapsed(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	start := now.Add(-time.Minute)
	end := start.Add(30 * time.Second)
	assert.Equal(t, "", Elapsed(nil, nil, now), "not started")
	assert.Equal(t, "1m0s", Elapsed(&start, nil, now), "still running")
	assert.Equal(t, "30s", Elapsed(&start, &end, now))
}

func TestWriteFields(t *testing.T) {
	// Arrange
	var b strings.Builder

	// Act
	err := WriteFields(&b, []Field{{Label: "Name", Value: "x"}, {Label: "Description"}})

	// Assert
	assert.NoError(t, err)
	assert.Equal(t, "Name:         x\nDescription:  <none>\n", b.String())
}

func TestWriteList(t *testing.T) {
	// Arrange
	var b strings.Builder

	// Act
	err := WriteList(&b, FormatJSON, []jsontext.Value{jsontext.Value(`{"b":1,"a":2}`)})

	// Assert
	assert.NoError(t, err)
	assert.Equal(t, "[\n  {\n    \"b\": 1,\n    \"a\": 2\n  }\n]\n", b.String())
}
