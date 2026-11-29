package event

import (
	"context"
	"strconv"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func evenToString(n int) (string, bool) { return strconv.Itoa(n), n%2 == 0 }

func TestPipe(t *testing.T) {
	tests := []struct {
		name string
		in   []int
		want []string
	}{
		{"maps in order", []int{0, 2, 4}, []string{"0", "2", "4"}},
		{"false drops", []int{1, 2, 3}, []string{"2"}},
		{"nothing in", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				in := make(chan int, len(tt.in))
				for _, n := range tt.in {
					in <- n
				}
				close(in)

				// Act
				out, err := Pipe(t.Context(), spawn, in, evenToString)
				require.NoError(t, err)
				var got []string
				for s := range out {
					got = append(got, s)
				}

				// Assert
				assert.Equal(t, tt.want, got)
			})
		})
	}
}

func TestPipeEndsWithItsContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(t.Context())
		in := make(chan int, 1)
		in <- 2
		out, err := Pipe(ctx, spawn, in, evenToString)
		require.NoError(t, err)
		synctest.Wait()

		// Act
		cancel()
		synctest.Wait()

		// Assert
		_, open := <-out
		assert.False(t, open)
	})
}

func TestPipeEndsWhenTheReaderStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		ctx, cancel := context.WithCancel(t.Context())
		in := make(chan int, 3)
		in <- 0
		in <- 2
		in <- 4
		out, err := Pipe(ctx, spawn, in, evenToString)
		require.NoError(t, err)

		// Act
		first := <-out
		cancel()
		synctest.Wait()

		// Assert
		assert.Equal(t, "0", first)
		_, open := <-out
		assert.False(t, open)
	})
}

func TestPipeRefused(t *testing.T) {
	// Arrange
	in := make(chan int, 1)
	in <- 2

	// Act
	out, err := Pipe(t.Context(), refuse, in, evenToString)

	// Assert: nothing started, so in still holds its value
	assert.Nil(t, out)
	require.ErrorIs(t, err, errRefused)
	assert.Equal(t, 2, <-in)
}
