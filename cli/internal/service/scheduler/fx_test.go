package scheduler

import (
	"testing"

	"github.com/alitto/pond/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/service"
)

func TestNewFxOptions(t *testing.T) {
	// Arrange
	var got service.ExecutionService
	app := fxtest.New(t,
		fx.Supply(config.Configuration{}),
		fx.Provide(func() service.RunnerFactory { return refusing(nil) }),
		fx.Provide(fx.Annotate(func() pond.Pool { return pond.NewPool(0, pond.WithoutPanicRecovery()) },
			fx.ResultTags(`name:"global"`))),
		NewFxOptions(),
		fx.Populate(&got),
	)
	app.RequireStart()
	defer app.RequireStop()

	// Act
	scheduled, err := got.Schedule(t.Context(), spec(t, "Release check"))
	require.NoError(t, err)
	_, waitErr := got.Wait(t.Context(), scheduled.ID)
	snapshot, getErr := got.Get(scheduled.ID)

	// Assert
	require.NoError(t, waitErr)
	require.NoError(t, getErr)
	assert.Equal(t, service.StateErrored, snapshot.State)
	assert.Empty(t, snapshot.EventID)
}
