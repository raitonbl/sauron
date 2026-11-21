package builtin

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	gh "github.com/google/go-github/v93/github"
	gl "gitlab.com/gitlab-org/api/client-go"
	"go.uber.org/fx"

	"github.com/delfimarime/hecate/cli/internal/app/config"
)

var (
	ErrNoRepository = errors.New("builtin: the configuration names no repository")
)

func newGitlabClient(cfg config.Configuration, hc *http.Client) (out struct {
	fx.Out
	Client *gl.Client
}, err error) {
	if cfg.Repository.Kind != config.KindGitLab {
		return out, nil
	}
	opts := []gl.ClientOptionFunc{gl.WithHTTPClient(hc)}
	if cfg.Repository.URL != "" {
		opts = append(opts, gl.WithBaseURL(cfg.Repository.URL))
	}
	if out.Client, err = gl.NewClient(cfg.Repository.Token, opts...); err != nil {
		return out, fmt.Errorf("builtin: gitlab client: %w", err)
	}
	return out, nil
}

func newGithubClient(cfg config.Configuration, hc *http.Client) (out struct {
	fx.Out
	Client *gh.Client
}, err error) {
	if cfg.Repository.Kind != config.KindGitHub {
		return out, nil
	}
	opts := []gh.ClientOptionsFunc{gh.WithHTTPClient(hc), gh.WithAuthToken(cfg.Repository.Token)}
	public, err := isPublicGitHubEndpoint(cfg.Repository.URL)
	if err != nil {
		return out, err
	}
	if !public {
		opts = append(opts, gh.WithEnterpriseURLs(cfg.Repository.URL, cfg.Repository.URL))
	}
	if out.Client, err = gh.NewClient(opts...); err != nil {
		return out, fmt.Errorf("builtin: github client: %w", err)
	}
	return out, nil
}

func isPublicGitHubEndpoint(endpointUrl string) (bool, error) {
	if endpointUrl == "" {
		return true, nil
	}
	u, err := url.Parse(endpointUrl)
	if err != nil {
		return false, fmt.Errorf("builtin: github url %q: %w", endpointUrl, err)
	}
	return u.Host == "github.com" || u.Host == "api.github.com", nil
}
