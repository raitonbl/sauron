package event

type settings struct {
	replay int
}

type Option func(*settings)

// Keeps the last n envelopes so a subscriber can resume after an id. The default, 0, keeps none.
func WithReplay(n int) Option {
	return func(s *settings) { s.replay = n }
}

const defaultBuffer = 256

type subscribeSettings[E any] struct {
	buffer   int
	blocking bool
	accept   func(E) bool
}

type SubscribeOption[E any] func(*subscribeSettings[E])

// Sets how many envelopes a subscription holds before it is dropped. The default is 256.
func WithBuffer[E any](n int) SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.buffer = n }
}

// Makes the publisher wait while the subscription's buffer is full instead of
// dropping it, so it loses nothing. Its owner must Close it, or Bus.Wait never returns.
func withBlocking[E any]() SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.blocking = true }
}

// A refused event takes no room in the buffer. accept also runs on the replay, never on a Reset; nil takes every event.
// It runs while the bus publishes, so it must not block, lock or publish.
func WithFilter[E any](accept func(E) bool) SubscribeOption[E] {
	return func(s *subscribeSettings[E]) { s.accept = accept }
}
