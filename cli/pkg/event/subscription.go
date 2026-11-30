package event

import "sync"

type Subscription[E any] struct {
	bus       *Bus[E]
	ch        chan Envelope[E]
	done      chan struct{} // closed by Close, so a publisher waiting on ch leaves without the turn
	accept    func(E) bool
	blocking  bool
	closeOnce sync.Once
	chClosed  bool // under the bus's turn: only the bus closes ch, and only once
	counted   bool // under the bus's turn: counted in the bus's openBlockingSubscriptions
}

// Closed when the subscription is closed or dropped, or the bus closes.
func (s *Subscription[E]) C() <-chan Envelope[E] {
	return s.ch
}

// Closes the subscription and frees a publisher waiting on it. It is idempotent.
func (s *Subscription[E]) Close() {
	s.closeOnce.Do(func() {
		// done is closed before taking the turn: a publisher blocked on ch holds the turn.
		close(s.done)
		s.bus.lock()
		defer s.bus.unlock()
		s.bus.closeSubscriptionLocked(s)
		if s.counted {
			s.counted = false
			s.bus.openBlockingSubscriptions.Done()
		}
	})
}

func (s *Subscription[E]) accepts(e E) bool {
	return s.accept == nil || s.accept(e)
}
