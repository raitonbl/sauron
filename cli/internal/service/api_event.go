package service

// Audience says which subscribers of the event stream an APIEvent is for.
type Audience int

const (
	// AudienceAll is every subscriber its execution filter lets through.
	AudienceAll Audience = iota
	// AudienceOverview is the subscribers without an executionId.
	AudienceOverview
	// AudienceExecution is the subscribers with this executionId.
	AudienceExecution
)

type APIEvent struct {
	ExecutionID string
	Audience    Audience
	Type        string
	// Data is the payload's JSON, encoded once.
	Data []byte
}

type ExecutionChangeKind int

const (
	ExecutionCreated ExecutionChangeKind = iota + 1
	ExecutionStateChanged
	ExecutionCountsChanged
	ExecutionDeleted
	ScenarioStateChanged
	ScenarioAttributeChanged
)

// ExecutionChange's pointers are into the fold and valid during the call.
type ExecutionChange struct {
	Kind      ExecutionChangeKind
	Execution ExecutionSnapshot
	Run       *RunState
	Scenario  *ScenarioState
	Step      *StepState
	Activity  bool
}

// EventEncoder turns a change into the API event that tells it.
type EventEncoder func(ExecutionChange) APIEvent
