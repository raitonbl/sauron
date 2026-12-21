package cmd

import (
	"errors"
	"net/http"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
)

// What an error says about the command, which decides its exit status.
type Kind int

const (
	// The command was written wrong and refused before anything ran: every error no mark names.
	KindUsage Kind = iota
	// The execution failed, a check found a file invalid, or the command was refused for what it names.
	KindFailed
	// The execution errored, or Sauron could not do the command's work.
	KindErrored
	// The execution was cancelled.
	KindCancelled
	// The Sauron server the command needs could not be reached.
	KindUnreachable
)

type kindError struct {
	error
	kind Kind
}

func (e kindError) Unwrap() error { return e.error }

// A server that cannot be reached is unreachable whatever marks it; else the first mark wins; else a refusal of the
// server is a failure, or an error when the server failed; and an error with none of these is a usage error.
func KindOf(err error) Kind {
	if errors.As(err, new(*client.UnreachableError)) {
		return KindUnreachable
	}
	var marked kindError
	if errors.As(err, &marked) {
		return marked.kind
	}
	var refused *client.APIError
	if errors.As(err, &refused) {
		if refused.Status >= http.StatusInternalServerError {
			return KindErrored
		}
		return KindFailed
	}
	return KindUsage
}

func asFailure(err error) error { return mark(err, KindFailed) }

func asErrored(err error) error { return mark(err, KindErrored) }

func asCancelled(err error) error { return mark(err, KindCancelled) }

func asUnreachable(err error) error { return mark(err, KindUnreachable) }

// Marks err with kind unless it already carries a mark, so a cause keeps the kind it was given. A use case's refusal
// (a request it cannot act on: a name nothing holds, a value its type refuses) is a failure, never an error of
// Sauron's, and the web API's refusal keeps the kind its status gives.
func mark(err error, kind Kind) error {
	if err == nil || errors.As(err, new(kindError)) {
		return err
	}
	if kind == KindErrored && errors.As(err, new(*appusecase.Error)) {
		kind = KindFailed
	}
	// The web API's answer already says which it is: KindOf reads its status.
	if kind == KindErrored && errors.As(err, new(*client.APIError)) {
		return err
	}
	return kindError{error: err, kind: kind}
}
