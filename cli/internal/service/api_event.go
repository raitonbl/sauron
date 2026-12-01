package service

type Audience int

const (
	// Every subscriber its execution filter lets through.
	AudienceAll Audience = iota
	// The subscribers without an executionId.
	AudienceOverview
	AudienceExecution
)

type APIEvent struct {
	ExecutionID string
	Audience    Audience
	Type        string
	// The payload's JSON, encoded once.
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

// The pointers are into the execution's run state and valid only during the encoder's call.
type ExecutionChange struct {
	Kind            ExecutionChangeKind
	Execution       ExecutionSnapshot
	Run             *RunState
	Scenario        *ScenarioState
	Step            *StepState
	ActivityChanged bool
}

type APIEventEncoder func(ExecutionChange) APIEvent
