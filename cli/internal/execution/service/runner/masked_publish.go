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
	if progressed, ok := e.(model.StepProgressedEvent); ok {
		progressed.Progress.Message = mask.Mask(progressed.Progress.Message)
		return progressed
	}
	return model.MapErrors(e, mask.MaskError)
}
