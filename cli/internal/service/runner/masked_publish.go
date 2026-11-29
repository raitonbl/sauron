package runner

import (
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/event"
	"github.com/raitonbl/sauron/cli/internal/service"
)

// newMaskedPublish is the run's one way out for an event: it masks mask's secrets, as the mask is
// at each event, in the event's error, then publishes on bus.
func newMaskedPublish(mask *config.SecretMask, bus *event.Bus[service.Event]) func(service.Event) {
	return func(e service.Event) { bus.Publish(maskEvent(mask, e)) }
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
