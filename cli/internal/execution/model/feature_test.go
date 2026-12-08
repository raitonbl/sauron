package model

import (
	"errors"
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
)

func TestSourcedPickleLine(t *testing.T) {
	tests := []struct {
		name     string
		scenario SourcedPickle
		want     int64
	}{
		{name: "no pickle", scenario: SourcedPickle{}, want: 0},
		{name: "no location", scenario: SourcedPickle{Pickle: &messages.Pickle{}}, want: 0},
		{name: "its location's line", scenario: SourcedPickle{Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.scenario.Line()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSourcedPickleLocation(t *testing.T) {
	tests := []struct {
		name     string
		scenario SourcedPickle
		want     string
	}{
		{name: "no pickle", scenario: SourcedPickle{Source: FeatureSource{Path: "a.feature"}}, want: "a.feature:0"},
		{name: "its path and line", scenario: SourcedPickle{Source: FeatureSource{Path: "projects/b/a.feature"}, Pickle: &messages.Pickle{Location: &messages.Location{Line: 7}}}, want: "projects/b/a.feature:7"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.scenario.Location()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFeatureFileGroupOf(t *testing.T) {
	grouped, ungrouped := &messages.Pickle{Id: "1"}, &messages.Pickle{Id: "2"}
	tests := []struct {
		name    string
		feature FeatureFile
		pickle  *messages.Pickle
		want    string
	}{
		{name: "a grouped pickle", feature: FeatureFile{GroupByPickleID: map[string]string{"1": "g"}}, pickle: grouped, want: "g"},
		{name: "a pickle in no group", feature: FeatureFile{GroupByPickleID: map[string]string{"1": "g"}}, pickle: ungrouped, want: ""},
		{name: "a feature with no group", feature: FeatureFile{}, pickle: grouped, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.feature.GroupOf(tt.pickle)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFeatureSourceDisplayPath(t *testing.T) {
	tests := []struct {
		name   string
		source FeatureSource
		want   string
	}{
		{name: "in a project", source: FeatureSource{Path: "/a/smoke/x.feature", Project: "smoke"}, want: "smoke/x.feature"},
		{name: "given directly", source: FeatureSource{Path: "/a/smoke/x.feature"}, want: "x.feature"},
		{name: "in a sub-folder", source: FeatureSource{Path: "/a/smoke/sub/x.feature", Project: "smoke", Dir: "sub"}, want: "smoke/sub/x.feature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := tt.source.DisplayPath()

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestLineError(t *testing.T) {
	// Arrange
	cause := errors.New("bad line")

	// Act
	err := error(&LineError{Line: 3, Err: cause})

	// Assert
	assert.Equal(t, "bad line", err.Error())
	assert.ErrorIs(t, err, cause)
}
