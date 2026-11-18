package extension

// Outcome is one of the three answers to a check.
type Outcome int

const (
	// OutcomeHolds means the expectation holds.
	OutcomeHolds Outcome = iota + 1
	// OutcomeNotYet means check again until the time runs out.
	OutcomeNotYet
	// OutcomeFailed means the expectation failed for good.
	OutcomeFailed
)
