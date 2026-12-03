package usecase

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

func requireRefusal(t *testing.T, err error, kind appusecase.ErrorKind) appusecase.Error {
	t.Helper()
	var refused *appusecase.Error
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, kind, refused.Kind)
	return *refused
}
