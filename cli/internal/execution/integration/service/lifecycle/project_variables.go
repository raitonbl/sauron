package lifecycle

import (
	"context"
	"errors"
	"fmt"

	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

var (
	ErrVariableNotPlain = errors.New("only a plain variable is changed, never one that may hold a secret")
	ErrVariableRepeated = errors.New("named twice")
)

type ExistingVariable struct {
	Value string
	// GitLab's; GitHub has none.
	Protected bool
	// Empty when the variable is plain; else why Sauron must not change it ("masked").
	NotPlain string
}

// The errors carry the provider's prefix. Create and Update push their own undo, the moment they
// change the project.
type VariableHost interface {
	RequireProject() error
	// By name.
	Variables(ctx context.Context) (map[string]ExistingVariable, error)
	CreateVariable(ctx context.Context, v service.Variable) error
	// Makes it plain: its value becomes v's and, on GitLab, it is no longer protected.
	UpdateVariable(ctx context.Context, v service.Variable, was ExistingVariable) error
}

// Every row is checked before the first is written, so a refused one changes nothing.
func PutVariables(ctx context.Context, prefix string, host VariableHost, variables []service.Variable) error {
	if err := host.RequireProject(); err != nil {
		return err
	}
	seen := make(map[string]bool, len(variables))
	for _, v := range variables {
		if seen[v.Name] {
			return fmt.Errorf("%s: project variable %q: %w", prefix, v.Name, ErrVariableRepeated)
		}
		seen[v.Name] = true
	}
	existing, err := host.Variables(ctx)
	if err != nil {
		return err
	}
	for _, v := range variables {
		if was, ok := existing[v.Name]; ok && was.NotPlain != "" {
			return fmt.Errorf("%s: project variable %q is %s: %w", prefix, v.Name, was.NotPlain, ErrVariableNotPlain)
		}
	}
	for _, v := range variables {
		if was, ok := existing[v.Name]; ok {
			err = host.UpdateVariable(ctx, v, was)
		} else {
			err = host.CreateVariable(ctx, v)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
