package service

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStatusIsFinal(t *testing.T) {
	tests := []struct {
		status Status
		want   bool
	}{
		{StatusPending, false},
		{StatusRunning, false},
		{StatusWaiting, false},
		{StatusSucceeded, true},
		{StatusFailed, true},
		{StatusCanceled, true},
		{StatusSkipped, true},
		{Status("UNKNOWN"), false},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			// Arrange
			s := tt.status

			// Act
			got := s.IsFinal()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseStatus(t *testing.T) {
	tests := []struct {
		in      string
		want    Status
		wantErr error
	}{
		{"PENDING", StatusPending, nil},
		{"RUNNING", StatusRunning, nil},
		{"WAITING", StatusWaiting, nil},
		{"SUCCEEDED", StatusSucceeded, nil},
		{"FAILED", StatusFailed, nil},
		{"CANCELED", StatusCanceled, nil},
		{"SKIPPED", StatusSkipped, nil},
		{"succeeded", "", ErrUnknownStatus},
		{"SUCCESS", "", ErrUnknownStatus},
		{"", "", ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := ParseStatus(in)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestStatusUnmarshalText(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    Status
		wantErr error
	}{
		{name: "a known status", text: "SUCCEEDED", want: StatusSucceeded},
		{name: "an unknown one keeps the old value, and leaves the text to the caller", text: "DONE", want: StatusPending, wantErr: ErrUnknownStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			s := StatusPending

			// Act
			err := s.UnmarshalText([]byte(tt.text))

			// Assert
			if tt.wantErr != nil {
				assert.Equal(t, tt.wantErr, err)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.want, s)
		})
	}
}

func TestReached(t *testing.T) {
	tests := []struct {
		name     string
		got      Status
		want     Status
		wantDone bool
		wantErr  error
	}{
		{"the final status expected", StatusSucceeded, StatusSucceeded, true, nil},
		{"a status that is not final, once seen", StatusRunning, StatusRunning, true, nil},
		{"WAITING, once seen", StatusWaiting, StatusWaiting, true, nil},
		{"still on the way to a final status", StatusRunning, StatusSucceeded, false, nil},
		{"still on the way to RUNNING", StatusPending, StatusRunning, false, nil},
		{"another final status", StatusFailed, StatusSucceeded, false, ErrUnexpectedStatus},
		{"a final status when RUNNING was expected", StatusSucceeded, StatusRunning, false, ErrUnexpectedStatus},
		{"WAITING when a final status was expected", StatusWaiting, StatusSucceeded, false, ErrUnexpectedStatus},
		{"WAITING when RUNNING was expected", StatusWaiting, StatusRunning, false, ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got, want := tt.got, tt.want

			// Act
			done, err := Reached(got, want)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}

func TestFinished(t *testing.T) {
	tests := []struct {
		status   Status
		wantDone bool
		wantErr  error
	}{
		{StatusPending, false, nil},
		{StatusRunning, false, nil},
		{StatusSucceeded, true, nil},
		{StatusFailed, true, nil},
		{StatusCanceled, true, nil},
		{StatusSkipped, true, nil},
		{StatusWaiting, false, ErrUnexpectedStatus},
	}
	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			// Arrange
			st := tt.status

			// Act
			done, err := Finished(st)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantDone, done)
		})
	}
}

func TestParseStartMode(t *testing.T) {
	tests := []struct {
		in      string
		want    StartMode
		wantErr error
	}{
		{"AUTO", StartAuto, nil},
		{"MANUAL", StartManual, nil},
		{"manual", "", ErrUnknownStartMode},
		{"", "", ErrUnknownStartMode},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := ParseStartMode(in)

			// Assert
			assert.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
