package executor

// Outcome is the result of one scenario.
type Outcome int

const (
	// OutcomePassed means every step passed.
	OutcomePassed Outcome = iota + 1
	// OutcomeFailed means a step ran and did not hold.
	OutcomeFailed
	// OutcomeErrored means the scenario could not be executed: a step the vocabulary
	// does not know, a misconfigured service, an unreachable system.
	OutcomeErrored
	// OutcomeSkipped means the run was cancelled before the scenario started.
	OutcomeSkipped
)

func (o Outcome) String() string {
	switch o {
	case OutcomePassed:
		return "passed"
	case OutcomeFailed:
		return "failed"
	case OutcomeErrored:
		return "errored"
	case OutcomeSkipped:
		return "skipped"
	default:
		return "unknown"
	}
}
