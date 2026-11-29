package event

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	t0         = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	errRefused = errors.New("refused")
)

// spawn and refuse stand for a pool's submit: the package has no pool.
func spawn(task func()) error {
	go task()
	return nil
}

func refuse(func()) error { return errRefused }

// queued drains what ch holds now, without waiting, and says whether ch is still open.
func queued[E any](ch <-chan Envelope[E]) (got []Envelope[E], open bool) {
	for {
		select {
		case env, ok := <-ch:
			if !ok {
				return got, false
			}
			got = append(got, env)
		default:
			return got, true
		}
	}
}

func idsOf[E any](envs []Envelope[E]) []string {
	ids := make([]string, len(envs))
	for i, env := range envs {
		ids[i] = env.ID
	}
	return ids
}

// publishN publishes 0..n-1 and returns their ids.
func publishN(b *Bus[int], n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = b.Publish(i)
	}
	return ids
}

// TestBusIDsAreMonotonic stamps the ids with the given times, as Publish does with the current time.
func TestBusIDsAreMonotonic(t *testing.T) {
	tests := []struct {
		name  string
		times []time.Time
	}{
		{name: "the clock goes back", times: []time.Time{t0, t0.Add(-time.Hour), t0, t0, t0}},
		{name: "one instant", times: slices.Repeat([]time.Time{t0}, 1000)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := New[int]()

			// Act
			ids := make([]string, len(tt.times))
			for i, at := range tt.times {
				ids[i] = b.newID(at)
			}

			// Assert
			for _, id := range ids {
				_, err := ulid.ParseStrict(id)
				require.NoError(t, err)
			}
			for i := 1; i < len(ids); i++ {
				assert.Less(t, ids[i-1], ids[i])
			}
		})
	}
}

func TestBusLastID(t *testing.T) {
	// Arrange
	b := New[int]()
	assert.Empty(t, b.LastID())

	// Act
	id := b.Publish(1)

	// Assert
	assert.Equal(t, id, b.LastID())
}

func TestBusPublishAfterClose(t *testing.T) {
	// Arrange
	b := New[int]()
	last := b.Publish(1)
	b.Close()
	b.Close()

	// Act
	id := b.Publish(2)

	// Assert
	assert.Empty(t, id)
	assert.Equal(t, last, b.LastID())
}

func TestBusPublishDelivers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange: the bubble's clock stands still
		b := New[int]()
		subs := []*Subscription[int]{b.Subscribe(""), b.Subscribe("")}

		// Act
		ids := publishN(b, 3)

		// Assert
		for _, sub := range subs {
			got, open := queued(sub.C())
			assert.True(t, open)
			assert.Equal(t, ids, idsOf(got))
			for i, env := range got {
				assert.Equal(t, i, env.Event)
				assert.Equal(t, time.Now(), env.At)
				assert.False(t, env.Reset)
			}
		}
	})
}

func TestBusDropsASlowSubscriber(t *testing.T) {
	// Arrange
	b := New[int]()
	slow := b.Subscribe("")
	reader := b.Subscribe("")
	var read []Envelope[int]

	// Act
	for i := range 257 {
		b.Publish(i)
		got, _ := queued(reader.C())
		read = append(read, got...)
	}
	b.Publish(257)

	// Assert
	got, open := queued(slow.C())
	assert.Len(t, got, 256)
	assert.False(t, open)
	assert.Len(t, read, 257)
	last, open := queued(reader.C())
	assert.True(t, open)
	require.Len(t, last, 1)
	assert.Equal(t, 257, last[0].Event)
}

func TestBusClose(t *testing.T) {
	// Arrange
	b := New[int]()
	first := b.Subscribe("")
	second := b.Subscribe("")
	closedEarly := b.Subscribe("")
	closedEarly.Close()
	ids := publishN(b, 2)

	// Act
	b.Close()

	// Assert
	got, open := queued(first.C())
	assert.Equal(t, ids, idsOf(got))
	assert.False(t, open)
	_, open = queued(second.C())
	assert.False(t, open)
	got, open = queued(closedEarly.C())
	assert.Empty(t, got)
	assert.False(t, open)
	got, open = queued(b.Subscribe("").C())
	assert.Empty(t, got)
	assert.False(t, open)
	assert.NotPanics(t, func() {
		first.Close()
		first.Close()
		b.Close()
	})
}

func TestBusSubscribeReplay(t *testing.T) {
	last := func(ids []string) []string { return ids[len(ids)-1:] }
	tests := []struct {
		name      string
		published int
		from      func(ids []string) string
		wantIDs   func(ids []string) []string
		wantReset bool
	}{
		{
			name:      "no id: live only",
			published: 3,
			from:      func([]string) string { return "" },
			wantIDs:   func([]string) []string { return []string{} },
		},
		{
			name:      "id in the ring",
			published: 3,
			from:      func(ids []string) string { return ids[0] },
			wantIDs:   func(ids []string) []string { return ids[1:] },
		},
		{
			name:      "replay larger than the buffer",
			published: 300,
			from:      func(ids []string) string { return ids[0] },
			wantIDs:   func(ids []string) []string { return ids[1:] },
		},
		{
			name:      "id older than the ring",
			published: 4097,
			from:      func(ids []string) string { return ids[0] },
			wantIDs:   last,
			wantReset: true,
		},
		{
			name:      "unknown id",
			published: 3,
			from:      func([]string) string { return "01ARZ3NDEKTSV4RRFFQ69G5FAV" },
			wantIDs:   last,
			wantReset: true,
		},
		{
			name:      "last id",
			published: 3,
			from:      func(ids []string) string { return ids[2] },
			wantIDs:   func([]string) []string { return []string{} },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			b := New[int](WithReplay(4096))
			ids := publishN(b, tt.published)
			want := tt.wantIDs(ids)

			// Act
			sub := b.Subscribe(tt.from(ids))
			// A full default buffer of live publishes must fit on top of the replay.
			live := publishN(b, 256)

			// Assert
			got, open := queued(sub.C())
			assert.True(t, open)
			require.Len(t, got, len(want)+len(live))
			assert.Equal(t, want, idsOf(got[:len(want)]))
			assert.Equal(t, live, idsOf(got[len(want):]))
			assert.Equal(t, tt.wantReset, got[0].Reset)
			resets := slices.DeleteFunc(slices.Clone(got), func(env Envelope[int]) bool { return !env.Reset })
			assert.LessOrEqual(t, len(resets), 1)
			for _, env := range resets {
				assert.Zero(t, env.Event)
			}
		})
	}
}

func TestBusResetWithoutEventsHasANewID(t *testing.T) {
	// Arrange
	b := New[int](WithReplay(8))

	// Act
	got, open := queued(b.Subscribe("nope").C())

	// Assert
	assert.True(t, open)
	require.Len(t, got, 1)
	assert.True(t, got[0].Reset)
	_, err := ulid.ParseStrict(got[0].ID)
	require.NoError(t, err)
	assert.Empty(t, b.LastID())
	assert.Less(t, got[0].ID, b.Publish(1))
}

func TestBusSubscribeAfterClose(t *testing.T) {
	// Arrange
	b := New[int](WithReplay(8))
	ids := publishN(b, 3)
	b.Close()

	// Act
	got, open := queued(b.Subscribe(ids[0]).C())

	// Assert
	assert.Equal(t, ids[1:], idsOf(got))
	assert.False(t, open)
}

func TestBusFilter(t *testing.T) {
	even := func(n int) bool { return n%2 == 0 }

	t.Run("refused events take no place", func(t *testing.T) {
		// Arrange
		b := New[int]()
		sub := b.Subscribe("", WithFilter(even))

		// Act
		for i := range 1000 {
			b.Publish(2*i + 1)
		}
		refused, refusedOpen := queued(sub.C())
		for i := range 256 {
			b.Publish(2 * i)
		}
		accepted, acceptedOpen := queued(sub.C())
		for i := range 256 {
			b.Publish(2 * i)
		}
		b.Publish(0)
		overflow, overflowOpen := queued(sub.C())

		// Assert
		assert.Empty(t, refused)
		assert.True(t, refusedOpen)
		assert.Len(t, accepted, 256)
		assert.True(t, acceptedOpen)
		assert.Len(t, overflow, 256)
		assert.False(t, overflowOpen)
	})

	t.Run("the replay is filtered", func(t *testing.T) {
		// Arrange
		b := New[int](WithReplay(16))
		ids := publishN(b, 10)

		// Act
		got, open := queued(b.Subscribe(ids[0], WithFilter(even)).C())

		// Assert
		assert.True(t, open)
		assert.Equal(t, []int{2, 4, 6, 8}, eventsOf(got))
	})

	t.Run("a Reset passes the filter", func(t *testing.T) {
		// Arrange
		b := New[int](WithReplay(16))
		publishN(b, 3)

		// Act
		got, open := queued(b.Subscribe("nope", WithFilter(func(int) bool { return false })).C())

		// Assert
		assert.True(t, open)
		require.Len(t, got, 1)
		assert.True(t, got[0].Reset)
	})

	t.Run("nil accepts everything", func(t *testing.T) {
		// Arrange
		b := New[int]()
		sub := b.Subscribe("", WithFilter[int](nil))

		// Act
		ids := publishN(b, 3)

		// Assert
		got, open := queued(sub.C())
		assert.True(t, open)
		assert.Equal(t, ids, idsOf(got))
	})

	t.Run("drop, resume, nothing lost", func(t *testing.T) {
		// Arrange
		b := New[int](WithReplay(4096))
		dropped := b.Subscribe("", WithBuffer[int](2), WithFilter(even))
		publishN(b, 10)
		seen, open := queued(dropped.C())
		require.False(t, open)
		require.NotEmpty(t, seen)

		// Act
		got, _ := queued(b.Subscribe(seen[len(seen)-1].ID, WithFilter(even)).C())

		// Assert
		assert.Equal(t, []int{0, 2}, eventsOf(seen))
		assert.Equal(t, []int{4, 6, 8}, eventsOf(got))
	})
}

func eventsOf[E any](envs []Envelope[E]) []E {
	events := make([]E, len(envs))
	for i, env := range envs {
		events[i] = env.Event
	}
	return events
}

func TestBusTotalOrder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		const senders, each = 16, 64
		b := New[int]()
		var consumed []Envelope[int]
		_, err := b.Attach(spawn, func(c <-chan Envelope[int]) {
			for env := range c {
				time.Sleep(time.Millisecond)
				consumed = append(consumed, env)
			}
		})
		require.NoError(t, err)
		dropping := b.Subscribe("", WithBuffer[int](1024))

		// Act
		var wg sync.WaitGroup
		for sender := range senders {
			wg.Go(func() {
				for i := range each {
					b.Publish(sender*1000 + i)
				}
			})
		}
		wg.Wait()
		b.Close()
		b.Wait()

		// Assert
		require.Len(t, consumed, senders*each)
		assert.True(t, slices.IsSortedFunc(consumed, func(x, y Envelope[int]) int {
			return strings.Compare(x.ID, y.ID)
		}))
		assert.Len(t, slices.Compact(idsOf(consumed)), senders*each)
		bySender := valuesBySender(consumed)
		for sender := range senders {
			assert.True(t, slices.IsSorted(bySender[sender]), "sender %d", sender)
			assert.Len(t, bySender[sender], each, "sender %d", sender)
		}
		dropped, open := queued(dropping.C())
		assert.False(t, open)
		assert.Equal(t, idsOf(consumed), idsOf(dropped))
	})
}

// valuesBySender splits sender*1000+i values by sender, keeping each sender's i in arrival order.
func valuesBySender(envs []Envelope[int]) map[int][]int {
	bySender := make(map[int][]int)
	for _, env := range envs {
		bySender[env.Event/1000] = append(bySender[env.Event/1000], env.Event%1000)
	}
	return bySender
}

func TestBusBlockingSubscriberIsLossless(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		sub := b.Subscribe("", withBlocking[int](), WithBuffer[int](0))
		var read []int
		readerDone := make(chan struct{})
		go func() {
			defer close(readerDone)
			for range 10 {
				time.Sleep(time.Second)
				read = append(read, (<-sub.C()).Event)
			}
		}()
		var published atomic.Int64

		// Act
		go func() {
			for i := range 10 {
				b.Publish(i)
				published.Add(1)
			}
		}()
		synctest.Wait()
		atStart := published.Load()
		<-readerDone
		synctest.Wait()

		// Assert
		assert.LessOrEqual(t, atStart, int64(1))
		assert.Equal(t, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, read)
		assert.EqualValues(t, 10, published.Load())
		sub.Close()
	})
}

func TestBusCloseThenWait(t *testing.T) {
	// A blocking subscription Wait never sees closed would leave Wait blocked forever: in the
	// bubble that is a deadlock, which fails the test.
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		var returned atomic.Int64
		seen := make([]int, 2)
		for i := range seen {
			_, err := b.Attach(spawn, func(c <-chan Envelope[int]) {
				for range c {
					time.Sleep(time.Second)
					seen[i]++
				}
				returned.Add(1)
			})
			require.NoError(t, err)
		}
		b.Subscribe("")
		publishN(b, 3)

		// Act
		b.Close()
		b.Wait()

		// Assert
		assert.EqualValues(t, 2, returned.Load())
		assert.Equal(t, []int{3, 3}, seen)
		b.Subscribe("", withBlocking[int]())
		b.Wait()
	})
}

func TestBusCloseWaitsForABlockedPublish(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		sub := b.Subscribe("", withBlocking[int](), WithBuffer[int](0))
		go b.Publish(1)
		synctest.Wait()
		closed := make(chan struct{})

		// Act
		go func() {
			b.Close()
			close(closed)
		}()
		synctest.Wait()
		closedBeforeRead := isClosed(closed)
		env := <-sub.C()
		synctest.Wait()

		// Assert
		assert.False(t, closedBeforeRead)
		assert.True(t, isClosed(closed))
		assert.Equal(t, 1, env.Event)
		_, open := queued(sub.C())
		assert.False(t, open)
		sub.Close()
	})
}

// isClosed says whether ch is closed, without waiting.
func isClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func TestBusAttachRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		var consumed atomic.Bool

		// Act
		sub, err := b.Attach(refuse, func(<-chan Envelope[int]) { consumed.Store(true) })

		// Assert: no blocking subscriber is left, so publishes beyond a buffer return and Wait ends
		assert.Nil(t, sub)
		require.ErrorIs(t, err, errRefused)
		for range 300 {
			assert.NotEmpty(t, b.Publish(1))
		}
		b.Close()
		b.Wait()
		assert.False(t, consumed.Load())
	})
}

func TestBusAttachReturnsItsSubscription(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		b := New[int]()
		returned := make(chan struct{})
		sub, err := b.Attach(spawn, func(c <-chan Envelope[int]) {
			for range c { //nolint:revive // drained until the subscription closes
			}
			close(returned)
		})
		require.NoError(t, err)

		// Act
		sub.Close()

		// Assert
		<-returned
		b.Close()
		b.Wait()
	})
}
