package validate

import (
	"github.com/delfimarime/hecate/cli/internal/engine/language"
	"github.com/delfimarime/hecate/cli/internal/engine/orchestrator"
)

// Request names what to validate.
type Request struct {
	// Paths are books (directories) or feature files.
	Paths []string
}

// Result reports every unit, in the order given.
type Result struct {
	Units []UnitReport
}

// Valid tells whether every unit is valid.
func (r *Result) Valid() bool {
	for _, u := range r.Units {
		if !u.Valid() {
			return false
		}
	}
	return true
}

// UnitReport is the verdict on one unit and each of its feature files.
type UnitReport struct {
	Unit     orchestrator.Unit
	Features []FeatureReport
}

// Valid tells whether every feature file of the unit is valid.
func (u UnitReport) Valid() bool {
	for _, f := range u.Features {
		if f.Err != nil {
			return false
		}
	}
	return true
}

// FeatureReport is the verdict on one feature file: Err is nil when it is valid.
type FeatureReport struct {
	Source    language.Source
	Scenarios int
	Err       error
}
