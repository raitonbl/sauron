package integration

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/raitonbl/sauron/plugin-sdk/step/expression"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/service"
)

func TestNewFxOption(t *testing.T) {
	// Arrange
	plugin := sourceOf(t, declared(t, typesOf(t, gitCI), "deployer", nil, "the service is up"), nil)
	var c SentenceCatalog
	app := fxtest.New(t,
		fx.NopLogger,
		fx.Supply(gitCI),
		NewFxOption(),
		AsSentenceSource(func() *MockBasedSentenceSource { return plugin }),
		fx.Populate(&c),
	)

	// Act
	app.RequireStart()
	defer app.RequireStop()

	// Assert
	got := c.Definitions()
	require.Len(t, got, len(coreSentences)+1)
	assert.Equal(t, "deployer", got[len(coreSentences)].Source)
}

func TestNewParameterTypes(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		value   string
		wantErr error
		wantMsg string
	}{
		{name: "a status Sauron has", text: "{status}", value: "SUCCEEDED"},
		{name: "a status Sauron does not have", text: "{status}", value: "DONE", wantErr: service.ErrUnknownStatus, wantMsg: `{status} "DONE": service: unknown status: "DONE"`},
		{name: "a value of a custom type", text: "scale to {replicas}", value: "5"},
		{name: "a value its custom type refuses", text: "scale to {replicas}", value: "6", wantMsg: `{replicas} "6": greater than 5`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			types, err := newParameterTypes(config.Configuration{Types: replicas})
			require.NoError(t, err)
			d, err := runtime.Declare(expression.MustParse(tt.text), types)
			require.NoError(t, err)

			// Act
			err = d.Check([]string{tt.value})

			// Assert
			if tt.wantMsg == "" {
				assert.NoError(t, err)
				return
			}
			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			}
			assert.EqualError(t, err, tt.wantMsg)
		})
	}
}

func TestNewParameterTypesStatusSchema(t *testing.T) {
	// Act
	types, err := newParameterTypes(config.Configuration{})

	// Assert
	require.NoError(t, err)
	want := make([]any, len(service.Statuses))
	for i, s := range service.Statuses {
		want[i] = string(s)
	}
	for _, pt := range types.All() {
		if pt.Name == "status" {
			assert.Equal(t, map[string]any{"type": "string", "enum": want}, pt.Schema)
			return
		}
	}
	t.Fatal("no {status} type")
}

func TestNewParameterTypesRefuses(t *testing.T) {
	// Act
	_, err := newParameterTypes(config.Configuration{Types: map[string]config.Type{"pause": {Type: "duration"}}})

	// Assert
	assert.EqualError(t, err, `runtime: type "pause": "duration" is not string, integer, number or boolean`)
}
