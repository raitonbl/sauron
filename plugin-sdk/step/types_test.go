package step

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestDateString(t *testing.T) {
	assert.Equal(t, "2026-01-02", Date{Year: 2026, Month: time.January, Day: 2}.String())
}
