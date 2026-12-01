package browser

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEnvironWithout(t *testing.T) {
	// Arrange
	t.Setenv("SAURON_REPOSITORY_TOKEN", "s3cr3t")
	t.Setenv("sauron_lower", "s3cr3t")
	t.Setenv("DISPLAY", ":0")

	// Act
	got := environWithout("sauron")

	// Assert
	assert.Contains(t, got, "DISPLAY=:0")
	assert.NotContains(t, got, "SAURON_REPOSITORY_TOKEN=s3cr3t")
	assert.NotContains(t, got, "sauron_lower=s3cr3t")
}
