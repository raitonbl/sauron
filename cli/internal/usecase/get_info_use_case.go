package usecase

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
)

type GetInfoRequest struct{}

type Info struct {
	Version            string         `json:"version"`
	Hash               string         `json:"hash,omitempty"`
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

func newGetInfoUseCase(build config.BuildInfo, cfg config.Configuration) UseCase[GetInfoRequest, *GetInfoResult] {
	return newUseCase(func(context.Context, GetInfoRequest) (*GetInfoResult, error) {
		info := &Info{
			Version:            build.Version,
			Hash:               build.Hash,
			Repository:         InfoRepository{Kind: cfg.Repository.Kind},
			Engine:             InfoEngine{Name: cfg.EngineName},
			MaximumConcurrency: config.MaxConcurrency(),
		}
		if e, ok := cfg.Engine(); ok {
			info.Engine.Kind = e.Kind
			// An engine that is the repository's own CI has the repository's kind.
			if e.IsRepository() {
				info.Engine.Kind = cfg.Repository.Kind
			}
		}
		return info, nil
	})
}
