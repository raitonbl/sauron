package step

import "fmt"

// MismatchError is a check that failed because what it found differs from what it
// expected. Sauron shows Expected and Actual side by side, and Err as the reason; an
// operation returns it as its Response's Error. A failure that is not a mismatch, such
// as a timeout or a transport error, is a plain error instead.
type MismatchError struct {
	Expected string
	Actual   string
	// Err is the reason, the error's message; without it the message is built from
	// Expected and Actual.
	Err error
}

func (e *MismatchError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("expected %s, got %s", e.Expected, e.Actual)
}

func (e *MismatchError) Unwrap() error { return e.Err }
