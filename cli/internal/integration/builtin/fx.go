package builtin

import (
	"go.uber.org/fx"
)

func NewFxOptions() fx.Option {
	return fx.Options(
		fx.Provide(
			newHTTPClient,
			newArgoClient,
			newGitlabClient,
			newGithubClient,
			newDriverFactory,
		),
	)
}
