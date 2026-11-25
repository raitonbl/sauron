package config

const (
	KindGitLab = "gitlab"
	KindGitHub = "github"
)

type Repository struct {
	Kind  string `mapstructure:"kind"`
	URL   string `mapstructure:"url"`
	Token string `mapstructure:"token"`
}

func (r Repository) IsSet() bool {
	return r.Kind != "" || r.URL != "" || r.Token != ""
}

func (r Repository) isGit() bool {
	return r.Kind == KindGitLab || r.Kind == KindGitHub
}

func (r Repository) validate() error {
	switch {
	case !r.IsSet():
		return nil
	case !r.isGit():
		return oneOf("repository: kind", r.Kind, KindGitLab, KindGitHub)
	default:
		return nil
	}
}
