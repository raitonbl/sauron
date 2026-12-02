package runtime

import (
	"context"

	"github.com/raitonbl/sauron/plugin-sdk/step"
)

type Invoker interface {
	compile(d Declaration, b *Binder) (invocation, error)
}

type DynamicValueSource interface {
	Snapshot() map[string]any
	GitRef() (step.GitRef, bool)
	Workflow() (step.Workflow, bool)
	Files() map[string]string
}

type Resolver func(ctx context.Context, text string) (string, error)
