package model

// Sealed: the events are the types of this file that implement it.
type Event interface {
	event()
}
