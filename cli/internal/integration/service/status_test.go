package service

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/raitonbl/sauron/plugin-sdk/step"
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
			require.ErrorIs(t, err, tt.wantErr)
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
			require.ErrorIs(t, err, tt.wantErr)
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
		// Set for a mismatch: what was expected, then what was found.
		wantMismatch []string
	}{
		{"the final status expected", StatusSucceeded, StatusSucceeded, true, nil, nil},
		{"a status that is not final, once seen", StatusRunning, StatusRunning, true, nil, nil},
		{"WAITING, once seen", StatusWaiting, StatusWaiting, true, nil, nil},
		{"still on the way to a final status", StatusRunning, StatusSucceeded, false, nil, nil},
		{"still on the way to RUNNING", StatusPending, StatusRunning, false, nil, nil},
		{"another final status", StatusFailed, StatusSucceeded, false, ErrUnexpectedStatus, []string{"SUCCEEDED", "FAILED"}},
		{"a final status when RUNNING was expected", StatusSucceeded, StatusRunning, false, ErrUnexpectedStatus, []string{"RUNNING", "SUCCEEDED"}},
		{"WAITING when a final status was expected", StatusWaiting, StatusSucceeded, false, ErrUnexpectedStatus, []string{"SUCCEEDED", "WAITING"}},
		{"WAITING when RUNNING was expected", StatusWaiting, StatusRunning, false, ErrUnexpectedStatus, []string{"RUNNING", "WAITING"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			got, want := tt.got, tt.want

			// Act
			done, err := Reached(got, want)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.wantDone, done)
			if tt.wantMismatch != nil {
				mismatch, ok := errors.AsType[*step.MismatchError](err)
				require.True(t, ok)
				assert.Equal(t, tt.wantMismatch, []string{mismatch.Expected, mismatch.Actual})
			}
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
			require.ErrorIs(t, err, tt.wantErr)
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
		{"manual", "", errUnknownStartMode},
		{"", "", errUnknownStartMode},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			// Arrange
			in := tt.in

			// Act
			got, err := parseStartMode(in)

			// Assert
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}
