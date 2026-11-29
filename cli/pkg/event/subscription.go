package event

import "sync"

// Subscription receives a bus's envelopes on C until it is closed, dropped or the bus closes.
type Subscription[E any] struct {
	bus       *Bus[E]
	ch        chan Envelope[E]
	done      chan struct{} // closed by Close, so a publisher waiting on ch leaves without the turn
	accept    func(E) bool  // nil: every event
	blocking  bool
	closeOnce sync.Once
	chClosed  bool // under the bus's turn: only the bus closes ch, and only once
	counted   bool // under the bus's turn: counted in the bus's blocking WaitGroup
}

// C returns the channel the envelopes arrive on. It is closed when the subscription ends.
func (s *Subscription[E]) C() <-chan Envelope[E] {
	return s.ch
}

// Close ends the subscription and closes its channel. It frees a publisher waiting on this
// subscription. It is idempotent.
func (s *Subscription[E]) Close() {
	s.closeOnce.Do(func() {
		// done is closed before taking the turn: a publisher blocked on ch holds the turn.
		close(s.done)
		s.bus.lock()
		defer s.bus.unlock()
		s.bus.forget(s)
		if s.counted {
			s.counted = false
			s.bus.blocking.Done()
		}
	})
}

func (s *Subscription[E]) accepts(e E) bool {
	return s.accept == nil || s.accept(e)
}
