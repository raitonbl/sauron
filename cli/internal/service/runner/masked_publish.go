package runner

import (
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// The run's only way out for an event; the mask is read at each event, so it covers secrets learnt mid-run.
func newMaskedPublish(mask *config.SecretMask, bus *event.Bus[service.Event]) func(service.Event) {
	return func(e service.Event) { bus.Publish(maskEvent(mask, e)) }
}

func maskEvent(mask *config.SecretMask, e service.Event) service.Event {
	switch e := e.(type) {
	case service.StepFinishedEvent:
		e.Err = mask.MaskError(e.Err)
		return e
	case service.StepProgressedEvent:
		e.Progress.Message = mask.Mask(e.Progress.Message)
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
