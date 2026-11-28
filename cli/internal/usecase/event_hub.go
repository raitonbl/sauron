package usecase

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

const (
	eventRingSize        = 4096
	subscriberBufferSize = 256
)

const (
	EventTypeExecutionCreate               = "ExecutionCreateEvent"
	EventTypeExecutionStateChange          = "ExecutionStateChangeEvent"
	EventTypeExecutionAttributeValueChange = "ExecutionAttributeValueChangeEvent"
	EventTypeExecutionDelete               = "ExecutionDeleteEvent"
	EventTypeScenarioStateChange           = "ScenarioStateChangeEvent"
	EventTypeScenarioAttributeValueChange  = "ScenarioAttributeValueChangeEvent"
	EventTypeStreamReset                   = "StreamResetEvent"
)

// StreamEvent's Data is the marshalled envelope {eventId, eventTime, eventType, event}, shared by every reader.
type StreamEvent struct {
	ID   string
	Type string
	Data []byte
}

type EventSubscription struct {
	Events <-chan StreamEvent // closed when the subscriber is dropped, closed by Close, or the hub stops
	Close  func()             // idempotent
}

type eventAudience int

const (
	audienceAll       eventAudience = iota // every subscriber the execution filter lets through
	audienceOverview                       // subscribers without an executionId
	audienceExecution                      // subscribers with this executionId
)

type hubEvent struct {
	StreamEvent
	executionID string
	audience    eventAudience
}

type hubSubscriber struct {
	ch          chan StreamEvent
	executionID string
}

func (s *hubSubscriber) accepts(e hubEvent) bool {
	if s.executionID == "" {
		return e.audience == audienceAll || e.audience == audienceOverview
	}
	return e.executionID == s.executionID && (e.audience == audienceAll || e.audience == audienceExecution)
}

type eventEnvelope struct {
	EventID   string    `json:"eventId"`
	EventTime time.Time `json:"eventTime"`
	EventType string    `json:"eventType"`
	Event     any       `json:"event"`
}

type eventHub struct {
	mu          sync.Mutex
	now         func() time.Time
	entropy     *ulid.MonotonicEntropy
	lastMs      uint64
	ring        []hubEvent
	next        int
	count       int
	subscribers map[*hubSubscriber]struct{}
	closed      bool
}

func newEventHub() *eventHub {
	return &eventHub{
		now:         time.Now,
		entropy:     ulid.Monotonic(rand.Reader, 0),
		ring:        make([]hubEvent, eventRingSize),
		subscribers: map[*hubSubscriber]struct{}{},
	}
}

// publish never blocks: a subscriber whose buffer is full is closed and forgotten.
func (h *eventHub) publish(executionID string, audience eventAudience, eventType string, payload any) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := hubEvent{StreamEvent: h.newEvent(eventType, payload), executionID: executionID, audience: audience}
	h.ring[h.next] = e
	h.next = (h.next + 1) % eventRingSize
	h.count = min(h.count+1, eventRingSize)
	for s := range h.subscribers {
		if !s.accepts(e) {
			continue
		}
		select {
		case s.ch <- e.StreamEvent:
		default:
			h.drop(s)
		}
	}
	return e.ID
}

// subscribe replays the ring after lastEventID, or starts with a StreamResetEvent when that id is gone.
func (h *eventHub) subscribe(lastEventID, executionID string) *EventSubscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := &hubSubscriber{executionID: executionID}
	var queued []StreamEvent
	if lastEventID != "" {
		if replayed, found := h.after(lastEventID); found {
			for _, e := range replayed {
				if s.accepts(e) {
					queued = append(queued, e.StreamEvent)
				}
			}
		} else {
			queued = append(queued, h.reset())
		}
	}
	s.ch = make(chan StreamEvent, subscriberBufferSize+len(queued))
	for _, e := range queued {
		s.ch <- e
	}
	if h.closed {
		close(s.ch)
	} else {
		h.subscribers[s] = struct{}{}
	}
	return &EventSubscription{
		Events: s.ch,
		Close: func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.drop(s)
		},
	}
}

func (h *eventHub) lastEventID() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lastID()
}

func (h *eventHub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subscribers {
		h.drop(s)
	}
}

// drop closes s's channel once; the caller holds the lock.
func (h *eventHub) drop(s *hubSubscriber) {
	if _, ok := h.subscribers[s]; !ok {
		return
	}
	delete(h.subscribers, s)
	close(s.ch)
}

func (h *eventHub) lastID() string {
	if h.count == 0 {
		return ""
	}
	return h.ring[(h.next-1+eventRingSize)%eventRingSize].ID
}

// after returns the ring's events newer than id, oldest first, and whether id is in the ring.
func (h *eventHub) after(id string) ([]hubEvent, bool) {
	oldest := (h.next - h.count + eventRingSize) % eventRingSize
	for i := range h.count {
		if h.ring[(oldest+i)%eventRingSize].ID != id {
			continue
		}
		later := make([]hubEvent, 0, h.count-i-1)
		for j := i + 1; j < h.count; j++ {
			later = append(later, h.ring[(oldest+j)%eventRingSize])
		}
		return later, true
	}
	return nil, false
}

// reset is never put in the ring; it carries the last id so a reconnect after it resumes from there.
func (h *eventHub) reset() StreamEvent {
	if id := h.lastID(); id != "" {
		return h.marshal(id, h.now(), EventTypeStreamReset, struct{}{})
	}
	return h.newEvent(EventTypeStreamReset, struct{}{})
}

func (h *eventHub) newEvent(eventType string, payload any) StreamEvent {
	now := h.now()
	h.lastMs = max(ulid.Timestamp(now), h.lastMs)
	id := ulid.MustNew(h.lastMs, h.entropy).String()
	return h.marshal(id, now, eventType, payload)
}

func (h *eventHub) marshal(id string, at time.Time, eventType string, payload any) StreamEvent {
	data, err := json.Marshal(eventEnvelope{EventID: id, EventTime: at.UTC(), EventType: eventType, Event: payload})
	if err != nil {
		panic(fmt.Sprintf("event hub: marshal %s: %v", eventType, err))
	}
	return StreamEvent{ID: id, Type: eventType, Data: data}
}
