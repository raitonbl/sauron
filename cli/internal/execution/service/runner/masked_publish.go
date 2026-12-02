package runner

import (
	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/pkg/event"
)

// The run's only way out for an event; the mask is read at each event, so it covers secrets learnt mid-run.
func newMaskedPublish(mask *config.SecretMask, bus *event.Bus[model.Event]) func(model.Event) {
	return func(e model.Event) { bus.Publish(maskEvent(mask, e)) }
}

func maskEvent(mask *config.SecretMask, e model.Event) model.Event {
	switch e := e.(type) {
	case model.StepFinishedEvent:
		e.Err = mask.MaskError(e.Err)
		return e
	case model.StepProgressedEvent:
		e.Progress.Message = mask.Mask(e.Progress.Message)
		return e
	case model.ScenarioFinishedEvent:
		e.Result.Err = mask.MaskError(e.Result.Err)
		return e
	case model.RunFinishedEvent:
		e.Err = mask.MaskError(e.Err)
		return e
	default:
		return e
	}
}
