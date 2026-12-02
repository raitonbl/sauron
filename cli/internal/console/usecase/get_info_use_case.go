package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
)

type GetInfoRequest struct{}

type Info struct {
	Version string `json:"version"`
	Hash    string `json:"hash,omitempty"`
	// Masked: it is sent in a response.
	Home               string         `json:"home"`
	Repository         InfoRepository `json:"repository"`
	Engine             InfoEngine     `json:"engine"`
	MaximumConcurrency int            `json:"maximumConcurrency"`
}

type InfoRepository struct {
	Kind string `json:"kind,omitempty"`
}

type InfoEngine struct {
	Name string `json:"name,omitempty"`
	Kind string `json:"kind,omitempty"`
}

type GetInfoResult = Info

func newGetInfoUseCase(build config.BuildInfo, cfg config.Configuration, mask *config.SecretMask) appusecase.UseCase[GetInfoRequest, *GetInfoResult] {
	return appusecase.NewUseCase(func(context.Context, GetInfoRequest) (*GetInfoResult, error) {
		info := &Info{
			Version:            build.Version,
			Hash:               build.Hash,
			Home:               mask.Mask(cfg.Home),
			Repository:         InfoRepository{Kind: cfg.Repository.Kind},
			Engine:             InfoEngine{Name: cfg.EngineName},
			MaximumConcurrency: config.MachineConcurrencyLimit(),
		}
		if e, ok := cfg.Engine(); ok {
			info.Engine.Kind = e.Kind
			if e.IsRepositoryCI() {
				info.Engine.Kind = cfg.Repository.Kind
			}
		}
		return info, nil
	})
}
