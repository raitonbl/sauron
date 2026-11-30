// Package event is an ordered, in-memory publish and subscribe bus.
package event

import (
	"crypto/rand"
	"slices"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

type Envelope[E any] struct {
	ID    string // ULID, strictly increasing per bus
	At    time.Time
	Event E    // zero when Reset
	Reset bool // first envelope when the requested id is not in the ring
}

// Delivers every published event, in one total order, to its subscriptions.
type Bus[E any] struct {
	// A 1-slot channel rather than a mutex so a publisher waiting for it inside a
	// synctest bubble is durably blocked. Every field below is read and written only while holding it.
	turn      chan struct{}
	entropy   *ulid.MonotonicEntropy
	lastMs    uint64
	lastID    string
	ring      []Envelope[E] // empty without WithReplay
	ringNext  int
	ringCount int
	subs      map[*Subscription[E]]struct{}
	closed    bool

	openBlockingSubscriptions sync.WaitGroup
}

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

// Returns the event's id, or "" once the bus is closed. A subscriber must not publish on the bus it reads,
// nor a WithFilter accept block, lock or publish: both run while the publisher holds the bus.
func (b *Bus[E]) Publish(e E) string {
	b.lock()
	defer b.unlock()
	if b.closed {
		return ""
	}
	at := time.Now()
	env := Envelope[E]{ID: b.newID(at), At: at, Event: e}
	b.lastID = env.ID
	b.storeInRingLocked(env)
	for sub := range b.subs {
		if sub.accepts(e) {
			b.deliverLocked(sub, env)
		}
	}
	return env.ID
}

// A blocking subscription makes the publisher wait, holding the lock, until there is room or its owner closes it.
// A full dropping subscription is closed and forgotten, so a slow reader never holds up the publisher or the others.
func (b *Bus[E]) deliverLocked(sub *Subscription[E], env Envelope[E]) {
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
		b.closeSubscriptionLocked(sub)
	}
}

func (b *Bus[E]) closeSubscriptionLocked(sub *Subscription[E]) {
	delete(b.subs, sub)
	if !sub.chClosed {
		sub.chClosed = true
		close(sub.ch)
	}
}

func (b *Bus[E]) storeInRingLocked(env Envelope[E]) {
	n := len(b.ring)
	if n == 0 {
		return
	}
	b.ring[b.ringNext] = env
	b.ringNext = (b.ringNext + 1) % n
	b.ringCount = min(b.ringCount+1, n)
}

// Oldest first; the bool is whether id is in the ring.
func (b *Bus[E]) ringAfterLocked(id string) ([]Envelope[E], bool) {
	n := len(b.ring)
	if n == 0 {
		return nil, false
	}
	oldest := (b.ringNext - b.ringCount + n) % n
	for i := range b.ringCount {
		if b.ring[(oldest+i)%n].ID != id {
			continue
		}
		later := make([]Envelope[E], 0, b.ringCount-i-1)
		for j := i + 1; j < b.ringCount; j++ {
			later = append(later, b.ring[(oldest+j)%n])
		}
		return later, true
	}
	return nil, false
}

// What a subscription from id receives before the live events: nothing for "", the later envelopes accept takes when id
// is in the ring, else one Reset. A Reset never enters the ring nor meets accept, and before the first publish its id is a
// new one that LastID does not report.
func (b *Bus[E]) replayLocked(from string, accept func(E) bool) []Envelope[E] {
	if from == "" {
		return nil
	}
	if later, ok := b.ringAfterLocked(from); ok {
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

// Delivers the envelopes the ring holds after from, then the live ones. "" asks for live events only; an id the
// ring does not hold starts the subscription with one Reset envelope. On a closed bus the channel holds the replay and is
// already closed.
func (b *Bus[E]) Subscribe(from string, opts ...SubscribeOption[E]) *Subscription[E] {
	s := subscribeSettings[E]{buffer: defaultBuffer}
	for _, opt := range opts {
		opt(&s)
	}
	b.lock()
	defer b.unlock()
	queued := b.replayLocked(from, s.accept)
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
		b.openBlockingSubscriptions.Add(1)
	}
	return sub
}

// Consumes the live events on a blocking subscription in a task of the submitter and closes it when consume returns.
// A refused task leaves no subscription. Attach before Close: Wait does not count a consumer attached to a closed bus.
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

// Keeps ids strictly increasing when the clock goes back or many ids share a millisecond.
func (b *Bus[E]) newID(at time.Time) string {
	b.lastMs = max(ulid.Timestamp(at), b.lastMs)
	return ulid.MustNew(b.lastMs, b.entropy).String()
}

// "" before the first publish.
func (b *Bus[E]) LastID() string {
	b.lock()
	defer b.unlock()
	return b.lastID
}

// Later publishes return "" and every subscription's channel is closed, after what it already holds. A publish waiting on
// a blocking subscription finishes first. It is idempotent.
func (b *Bus[E]) Close() {
	b.lock()
	defer b.unlock()
	b.closed = true
	for sub := range b.subs {
		b.closeSubscriptionLocked(sub)
	}
}

// Returns once every blocking subscription registered before Close has been closed by its
// owner. Call it after Close; a blocking subscription whose owner never calls Close keeps it waiting.
func (b *Bus[E]) Wait() {
	b.openBlockingSubscriptions.Wait()
}
