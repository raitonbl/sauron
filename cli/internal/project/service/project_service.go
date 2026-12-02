package service

import (
	"context"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	"github.com/raitonbl/sauron/cli/internal/project/model"
	"github.com/raitonbl/sauron/cli/internal/project/service/git"
)

// Both the ProjectService and execution's ProjectResolver.
type projectService struct {
	cfg        config.Configuration
	executions service.ExecutionService
	discovery  service.DiscoveryService
	git        *git.Client
}

func newProjectService(cfg config.Configuration, executions service.ExecutionService, discovery service.DiscoveryService, client *git.Client) *projectService {
	return &projectService{cfg: cfg, executions: executions, discovery: discovery, git: client}
}

func (s *projectService) List(context.Context) ([]model.Summary, error) {
	return nil, errNotImplemented
}

func (s *projectService) Get(context.Context, string) (model.Summary, error) {
	return model.Summary{}, errNotImplemented
}

func (s *projectService) Add(context.Context, AddRequest) (model.Summary, error) {
	return model.Summary{}, errNotImplemented
}

func (s *projectService) UpdateRef(context.Context, string, string) (model.Summary, error) {
	return model.Summary{}, errNotImplemented
}

func (s *projectService) Fetch(context.Context, string) (string, error) {
	return "", errNotImplemented
}

func (s *projectService) Remove(context.Context, string) error {
	return errNotImplemented
}

func (s *projectService) ReadFile(context.Context, string, string, string) ([]byte, error) {
	return nil, errNotImplemented
}

func (s *projectService) Browse(context.Context, string, string) (model.Tree, error) {
	return model.Tree{}, errNotImplemented
}

func (s *projectService) Open(context.Context, string, string) (*service.ProjectSource, error) {
	return nil, errNotImplemented
}

func (s *projectService) Checkout(context.Context, string, string, string) (*service.ProjectSource, error) {
	return nil, errNotImplemented
}
