package runs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"
)

func TestCoreNegated(t *testing.T) {
	// Arrange
	r, _ := newTracker(t)
	c := NewCore(expect.New("acme", &expect.MockBasedSource{}), r)

	// Act
	n := c.Negated()

	// Assert
	assert.True(t, n.IsNegated())
	assert.False(t, c.IsNegated(), "the positive form is left as it is")
	require.NoError(t, n.Started(testRun, "ci"))
	id, known := c.Known()
	assert.True(t, known, "both forms follow the same run")
	assert.Equal(t, testRun, id)
}
