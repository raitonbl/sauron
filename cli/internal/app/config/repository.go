package config

import "errors"

const (
	KindGitLab = "gitlab"
	KindGitHub = "github"
)

type Repository struct {
	Kind  string `mapstructure:"kind"`
	URL   string `mapstructure:"url"`
	Token string `mapstructure:"token" secret:"true"`
	// The template of the message of every commit a scenario pushes.
	CommitMessage string `mapstructure:"commit_message"`
}

func (r Repository) IsSet() bool {
	return r.Kind != "" || r.URL != "" || r.Token != ""
}

func (r Repository) isGit() bool {
	return r.Kind == KindGitLab || r.Kind == KindGitHub
}

func (r Repository) validate() error {
	if !r.IsSet() {
		return nil
	}
	var err error
	if !r.isGit() {
		err = notOneOfError("repository: kind", r.Kind, KindGitLab, KindGitHub)
	}
	return errors.Join(err, checkNoCredentials("repository.url", r.URL, "set repository.token"))
}
