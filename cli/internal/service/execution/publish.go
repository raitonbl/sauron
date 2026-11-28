package execution

import (
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// newPublish is the run's one way out for an event: it masks mask's secrets, as the mask is
// at each event, in the event's error, then tells next.
func newPublish(mask *config.SecretMask, next service.Monitor) func(service.Event) {
	return func(e service.Event) { next.Notify(maskEvent(mask, e)) }
}

func maskEvent(mask *config.SecretMask, e service.Event) service.Event {
	switch e := e.(type) {
	case service.StepFinishedEvent:
		e.Err = mask.MaskError(e.Err)
		return e
	case service.ScenarioFinishedEvent:
		e.Result.Err = mask.MaskError(e.Result.Err)
		return e
	case service.RunFinishedEvent:
		e.Err = mask.MaskError(e.Err)
		return e
	default:
		return e
	}
}
