package model

import "context"

// The execution, the project, the feature and the scenario a scenario runs as; Project is "" for a feature file
// run on its own.
type ScenarioIdentity struct {
	ExecutionID, ExecutionName string
	Project, Feature           string
	Scenario                   string
}

type scenarioIdentityKey struct{}

func WithScenarioIdentity(ctx context.Context, id ScenarioIdentity) context.Context {
	return context.WithValue(ctx, scenarioIdentityKey{}, id)
}

// The zero value when ctx carries none.
func ScenarioIdentityOf(ctx context.Context) ScenarioIdentity {
	id, _ := ctx.Value(scenarioIdentityKey{}).(ScenarioIdentity)
	return id
}
