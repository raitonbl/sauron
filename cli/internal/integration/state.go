package integration

import (
	"sync"

	"github.com/delfimarime/hecate/cli/pkg/plugin"
)

type stateImplementation struct {
	values *sync.Map
	ref    *plugin.GitRef
}

func (*stateImplementation) Set(key string, value any) error {
	return nil
}

func (*stateImplementation) Get(key string, out any) error {
	return nil
}

func (*stateImplementation) WithGitRef(ref plugin.GitRef) error {
	return nil
}

func (*stateImplementation) GitRef() (plugin.GitRef, bool, error) {
	return plugin.GitRef{}, false, nil
}
