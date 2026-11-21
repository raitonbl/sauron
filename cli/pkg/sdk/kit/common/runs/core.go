package runs

import "github.com/delfimarime/hecate/cli/pkg/sdk/kit/common/expect"

// Core is what a provider's engine embeds: the expectations and the run they refer
// to, negated together, so a negated engine reads the same run as the positive one.
type Core[ID comparable, T any] struct {
	expect.Expectations
	Tracker[ID, T]
}

// NewCore returns the positive Core of x and r.
func NewCore[ID comparable, T any](x expect.Expectations, r Tracker[ID, T]) Core[ID, T] {
	return Core[ID, T]{Expectations: x, Tracker: r}
}

// Negated returns c with the expectations and `a workflow should be triggered`
// negated.
func (c Core[ID, T]) Negated() Core[ID, T] {
	return Core[ID, T]{Expectations: c.Expectations.Negated(), Tracker: c.Tracker.Negated()}
}

// IsNegated reports whether c is negated.
func (c Core[ID, T]) IsNegated() bool {
	return c.negated
}
