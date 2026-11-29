// Package event is an ordered, in-memory publish and subscribe bus.
package event

import (
	"crypto/rand"
	"slices"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

// Envelope is one published event as a subscriber receives it.
type Envelope[E any] struct {
	ID    string    // ULID, strictly increasing per bus
	At    time.Time // when it was published
	Event E         // zero when Reset
	Reset bool      // first envelope when the requested id is not in the ring
}

// Bus delivers every published event, in one total order, to its subscriptions.
type Bus[E any] struct {
	// turn is a 1-slot channel rather than a mutex so a publisher waiting for it inside a
	// synctest bubble is durably blocked. Every field below is read and written only while holding it.
	turn    chan struct{}
	entropy *ulid.MonotonicEntropy
	lastMs  uint64
	lastID  string
	ring    []Envelope[E] // nil without WithReplay
	next    int           // the ring slot the next envelope goes to
	count   int           // how many ring slots hold an envelope
	subs    map[*Subscription[E]]struct{}
	closed  bool

	// blocking counts the registered blocking subscriptions not yet closed by their owner.
	blocking sync.WaitGroup
}

// New returns an open bus.
func New[E any](opts ...Option) *Bus[E] {
	var s settings
	for _, opt := range opts {
		opt(&s)
	}
	return &Bus[E]{
		turn:    make(chan struct{}, 1),
		entropy: ulid.Monotonic(rand.Reader, 0),
		ring:    make([]Envelope[E], max(s.replay, 0)),
		subs:    make(map[*Subscription[E]]struct{}),
	}
}

func (b *Bus[E]) lock()   { b.turn <- struct{}{} }
func (b *Bus[E]) unlock() { <-b.turn }

// Publish stamps e with a new id and the current time and returns the id, or "" once the bus is closed.
//
// A subscriber must not publish on the bus it reads, and a WithFilter accept must not block, lock
// or publish: both run while the publisher holds the bus.
func (b *Bus[E]) Publish(e E) string {
	b.lock()
	defer b.unlock()
	if b.closed {
		return ""
	}
	at := time.Now()
	env := Envelope[E]{ID: b.newID(at), At: at, Event: e}
	b.lastID = env.ID
	b.keep(env)
	for sub := range b.subs {
		if sub.accepts(e) {
			b.deliver(sub, env)
		}
	}
	return env.ID
}

// deliver hands env to sub. A blocking subscription makes the publisher wait, holding the turn,
// until there is room or its owner closes it. A full drop subscription is closed and forgotten, so
// a slow reader never holds up the publisher or the other subscriptions. Called under the turn.
func (b *Bus[E]) deliver(sub *Subscription[E], env Envelope[E]) {
	if sub.blocking {
		select {
		case sub.ch <- env:
		case <-sub.done:
		}
		return
	}
	select {
	case sub.ch <- env:
	default:
		b.forget(sub)
	}
}

// forget unregisters sub and closes its channel, once. Called under the turn.
func (b *Bus[E]) forget(sub *Subscription[E]) {
	delete(b.subs, sub)
	if !sub.chClosed {
		sub.chClosed = true
		close(sub.ch)
	}
}

// keep stores env in the ring, over the oldest one when it is full. Called under the turn.
func (b *Bus[E]) keep(env Envelope[E]) {
	n := len(b.ring)
	if n == 0 {
		return
	}
	b.ring[b.next] = env
	b.next = (b.next + 1) % n
	b.count = min(b.count+1, n)
}

// after returns the envelopes the ring holds after id, oldest first, and whether id is in the
// ring. Called under the turn.
func (b *Bus[E]) after(id string) ([]Envelope[E], bool) {
	n := len(b.ring)
	if n == 0 {
		return nil, false
	}
	oldest := (b.next - b.count + n) % n
	for i := range b.count {
		if b.ring[(oldest+i)%n].ID != id {
			continue
		}
		later := make([]Envelope[E], 0, b.count-i-1)
		for j := i + 1; j < b.count; j++ {
			later = append(later, b.ring[(oldest+j)%n])
		}
		return later, true
	}
	return nil, false
}

// replay returns what a subscription from id receives before the live events: nothing for "",
// the later envelopes accept takes when id is in the ring, else one Reset. A Reset never enters
// the ring nor meets accept, and before the first publish its id is a new one that LastID does not
// report. Called under the turn.
func (b *Bus[E]) replay(from string, accept func(E) bool) []Envelope[E] {
	if from == "" {
		return nil
	}
	if later, ok := b.after(from); ok {
		if accept == nil {
			return later
		}
		return slices.DeleteFunc(later, func(env Envelope[E]) bool { return !accept(env.Event) })
	}
	at := time.Now()
	id := b.lastID
	if id == "" {
		id = b.newID(at)
	}
	return []Envelope[E]{{ID: id, At: at, Reset: true}}
}

// Subscribe returns a subscription to the events published after from: the envelopes the ring
// holds after it, then the live ones. "" asks for live events only; an id the ring does not hold
// starts the subscription with one Reset envelope. On a closed bus the channel holds the replay
// and is already closed.
func (b *Bus[E]) Subscribe(from string, opts ...SubscribeOption[E]) *Subscription[E] {
	s := subscribeSettings[E]{buffer: defaultBuffer}
	for _, opt := range opts {
		opt(&s)
	}
	b.lock()
	defer b.unlock()
	queued := b.replay(from, s.accept)
	// The replay gets room of its own so it never eats the live buffer.
	sub := &Subscription[E]{
		bus:      b,
		ch:       make(chan Envelope[E], s.buffer+len(queued)),
		done:     make(chan struct{}),
		accept:   s.accept,
		blocking: s.blocking,
	}
	for _, env := range queued {
		sub.ch <- env
	}
	if b.closed {
		sub.chClosed = true
		close(sub.ch)
		return sub
	}
	b.subs[sub] = struct{}{}
	if sub.blocking {
		sub.counted = true
		b.blocking.Add(1)
	}
	return sub
}

// Attach consumes the live events on a blocking subscription in a task of the submitter and closes
// the subscription when consume returns. It returns the subscription, for its caller to close
// early; a refused task leaves no subscription. Attach before Close: Wait does not count a consumer
// attached to a closed bus.
func (b *Bus[E]) Attach(submit func(task func()) error, consume func(<-chan Envelope[E]), opts ...SubscribeOption[E]) (*Subscription[E], error) {
	sub := b.Subscribe("", append([]SubscribeOption[E]{withBlocking[E]()}, opts...)...)
	if err := submit(func() {
		defer sub.Close()
		consume(sub.C())
	}); err != nil {
		sub.Close()
		return nil, err
	}
	return sub, nil
}

// newID keeps ids strictly increasing when the clock goes back or many ids share a millisecond.
func (b *Bus[E]) newID(at time.Time) string {
	b.lastMs = max(ulid.Timestamp(at), b.lastMs)
	return ulid.MustNew(b.lastMs, b.entropy).String()
}

// LastID returns the id of the last published event, or "" before the first.
func (b *Bus[E]) LastID() string {
	b.lock()
	defer b.unlock()
	return b.lastID
}

// Close stops the bus: later publishes return "" and every subscription's channel is closed,
// after what it already holds. A publish waiting on a blocking subscription finishes first. It is
// idempotent.
func (b *Bus[E]) Close() {
	b.lock()
	defer b.unlock()
	b.closed = true
	for sub := range b.subs {
		b.forget(sub)
	}
}

// Wait returns once every blocking subscription registered before Close has been closed by its
// owner. Call it after Close; a blocking subscription whose owner never calls Close keeps it waiting.
func (b *Bus[E]) Wait() {
	b.blocking.Wait()
}
