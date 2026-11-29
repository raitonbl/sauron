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
