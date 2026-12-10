package service

import (
	"testing"

	messages "github.com/cucumber/messages/go/v34"
	"github.com/stretchr/testify/assert"
)

func TestPresetOf(t *testing.T) {
	tests := []struct {
		name string
		tags []string
		want string
	}{
		{name: "no tag", tags: []string{"@smoke"}, want: ""},
		{name: "the feature's", tags: []string{"@sauron_preset_dev", "@smoke"}, want: "dev"},
		{name: "the scenario's over the feature's", tags: []string{"@sauron_preset_dev", "@sauron_preset_staging"}, want: "staging"},
		{name: "a name it does not check", tags: []string{"@sauron_preset_Dev"}, want: "Dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := &messages.Pickle{}
			for _, tag := range tt.tags {
				p.Tags = append(p.Tags, &messages.PickleTag{Name: tag})
			}

			// Act
			got := PresetOf(p)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPresetOfFeature(t *testing.T) {
	tests := []struct {
		name string
		tags []string
		want string
	}{
		{name: "no tag", want: ""},
		{name: "no preset tag", tags: []string{"@smoke"}, want: ""},
		{name: "its preset tag", tags: []string{"@smoke", "@sauron_preset_dev"}, want: "dev"},
		{name: "the last of two", tags: []string{"@sauron_preset_dev", "@sauron_preset_staging"}, want: "staging"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := &messages.Feature{}
			for _, tag := range tt.tags {
				f.Tags = append(f.Tags, &messages.Tag{Name: tag})
			}

			// Act
			got := PresetOfFeature(f)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestValidPresetName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{name: "dev_2", want: true},
		{name: "Dev", want: false},
		{name: "dev-eu", want: true},
		{name: "-dev", want: false},
		{name: "dev.eu", want: false},
		{name: "", want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := ValidPresetName(tt.name)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPresetOfNoPickle(t *testing.T) {
	// Act
	got := PresetOf(nil)

	// Assert
	assert.Empty(t, got)
}

func TestPresetAmong(t *testing.T) {
	presets := map[string]bool{"dev": true}
	tests := []struct {
		name string
		tags []string
		want string
	}{
		{name: "no tag", tags: []string{"@smoke"}, want: ""},
		{name: "a preset it holds", tags: []string{"@sauron_preset_dev"}, want: "dev"},
		{name: "a tag that names no preset", tags: []string{"@sauron_preset_qa"}, want: ""},
		{name: "the nearest tag names none, whatever the feature's", tags: []string{"@sauron_preset_dev", "@sauron_preset_qa"}, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			p := &messages.Pickle{}
			for _, tag := range tt.tags {
				p.Tags = append(p.Tags, &messages.PickleTag{Name: tag})
			}

			// Act
			got := PresetAmong(p, presets)

			// Assert
			assert.Equal(t, tt.want, got)
		})
	}
}
