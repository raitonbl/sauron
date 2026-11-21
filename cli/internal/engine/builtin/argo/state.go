package argo

import "slices"

// State is what the Argo engine of one scenario keeps beyond the shared
// workflow.State.
type State struct {
	resources []Resource
}

// withResource notes an object the scenario created.
func (s *State) withResource(r Resource) {
	s.resources = append(s.resources, r)
}

// Resources returns every object the scenario created, in the order it created them.
func (s *State) Resources() []Resource {
	return slices.Clone(s.resources)
}

// Kind is the kind of object a scenario creates on Argo.
type Kind string

// KindWorkflow is a submitted workflow.
const KindWorkflow Kind = "workflow"

// Resource is an object a scenario created on Argo, in the client's namespace.
type Resource struct {
	Kind Kind
	Name string
}

// Removable reports whether cleanup removes the resource.
func (Resource) Removable() bool {
	return true
}
