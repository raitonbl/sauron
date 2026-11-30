package event

import (
	"sync"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
)

func TestSubscriptionCloseOrders(t *testing.T) {
	tests := []struct {
		name string
		opts []SubscribeOption[int]
		run  func(b *Bus[int], sub *Subscription[int])
	}{
		{
			name: "dropped, then Close",
			run: func(b *Bus[int], sub *Subscription[int]) {
				publishN(b, 2)
				sub.Close()
			},
		},
		{
			name: "Close, then a publish",
			run: func(b *Bus[int], sub *Subscription[int]) {
				sub.Close()
				b.Publish(1)
			},
		},
		{
			name: "bus closed, then Close",
			run: func(b *Bus[int], sub *Subscription[int]) {
				b.Close()
				sub.Close()
			},
		},
		{
			name: "Close, then bus closed",
			run: func(b *Bus[int], sub *Subscription[int]) {
				sub.Close()
				b.Close()
			},
		},
		{
			name: "Close from two goroutines at once",
			run: func(b *Bus[int], sub *Subscription[int]) {
				var wg sync.WaitGroup
				for range 16 {
					wg.Go(sub.Close)
				}
				wg.Go(func() { publishN(b, 2) })
				wg.Go(b.Close)
				wg.Wait()
			},
		},
		{
			name: "blocking: Close while a publisher waits",
			opts: []SubscribeOption[int]{withBlocking[int]()},
			run: func(b *Bus[int], sub *Subscription[int]) {
				go publishN(b, 3)
				synctest.Wait()
				sub.Close()
				synctest.Wait()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// Arrange
				b := New[int]()
				sub := b.Subscribe("", append([]SubscribeOption[int]{WithBuffer[int](1)}, tt.opts...)...)

				// Act
				act := func() { tt.run(b, sub) }

				// Assert
				assert.NotPanics(t, act)
				_, open := drainNow(sub.C())
				assert.False(t, open)
			})
		})
	}
}

func TestSubscriptionCloseFreesABlockedPublisher(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		sub := b.Subscribe("", withBlocking[int](), WithBuffer[int](0))
		returned := make(chan struct{})
		go func() {
			b.Publish(1)
			close(returned)
		}()
		synctest.Wait()
		returnedBeforeClose := isClosed(returned)

		// Act
		sub.Close()
		synctest.Wait()

		// Assert
		assert.False(t, returnedBeforeClose)
		assert.True(t, isClosed(returned))
		_, open := drainNow(sub.C())
		assert.False(t, open)
		b.Wait()
		assert.NotPanics(t, sub.Close)
		assert.NotEmpty(t, b.Publish(2))
	})
}
