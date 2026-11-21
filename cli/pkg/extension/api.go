package extension

import (
	"context"
	"io"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

type Factory interface {
	New(Configuration) (Extension, error)
	Capabilities(ctx context.Context) ([]Expression, error)
}

type Expression struct {
	Pattern   string
	Operation string
}

type Configuration struct{ Settings map[string]any }

type Extension interface {
	io.Closer
	Execute(context.Context, Request) (Response, error)
}

type Input struct {
	Values        map[string]any
	Configuration map[string]any
	GitRef        *plugin.GitRef
}

type Request struct {
	Input
	Method string
}

type Response struct {
	Input
	Error error
}
