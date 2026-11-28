package event

import "time"

type settings struct {
	replay int
	now    func() time.Time
}

// Option configures a Bus.
type Option func(*settings)

// WithReplay keeps the last n envelopes so a subscriber can resume after an id. The default, 0, keeps none.
func WithReplay(n int) Option {
	return func(s *settings) { s.replay = n }
}

// WithClock replaces time.Now as the source of ids and Envelope.At.
func WithClock(now func() time.Time) Option {
	return func(s *settings) { s.now = now }
}

const defaultBuffer = 256

type subscribeSettings[E any] struct {
	buffer   int
	blocking bool
	accept   func(E) bool
}

// SubscribeOption configures a Subscription.
type SubscribeOption[E any] func(*subscribeSettings[E])

// WithBuffer sets how many envelopes a subscription holds before it is dropped. The default is 256.
func WithBuffer[E any](n int) SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.buffer = n }
}

// WithBlocking makes the publisher wait while the subscription's buffer is full instead of
// dropping it, so it loses nothing. Its owner must Close it, or Bus.Wait never returns.
func WithBlocking[E any]() SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.blocking = true }
}

// WithFilter delivers only the events accept returns true for; a refused event takes no room in
// the buffer. accept also runs on the replay, never on a Reset. A nil accept takes every event.
//
// accept runs while the bus publishes, so it must not block, lock or publish.
func WithFilter[E any](accept func(E) bool) SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.accept = accept }
}
