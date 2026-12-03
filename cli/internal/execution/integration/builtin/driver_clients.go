package builtin

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"

	gh "github.com/google/go-github/v93/github"
	gl "gitlab.com/gitlab-org/api/client-go"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/builtin/gitlab"
)

var (
	errNoRepository = errors.New("builtin: the configuration names no repository")
)

func newGitlabClient(cfg config.Configuration, hc *http.Client) (*gl.Client, error) {
	opts := []gl.ClientOptionFunc{gl.WithHTTPClient(gitlab.NewTokenSafeHTTPClient(hc))}
	if cfg.Repository.URL != "" {
		opts = append(opts, gl.WithBaseURL(cfg.Repository.URL))
	}
	client, err := gl.NewClient(cfg.Repository.Token, opts...)
	if err != nil {
		return nil, fmt.Errorf("builtin: gitlab client: %w", err)
	}
	return client, nil
}

func newGithubClient(cfg config.Configuration, hc *http.Client) (*gh.Client, error) {
	opts := []gh.ClientOptionsFunc{gh.WithHTTPClient(hc), gh.WithAuthToken(cfg.Repository.Token)}
	public, err := isPublicGitHubEndpoint(cfg.Repository.URL)
	if err != nil {
		return nil, err
	}
	if !public {
		opts = append(opts, gh.WithEnterpriseURLs(cfg.Repository.URL, cfg.Repository.URL))
	}
	client, err := gh.NewClient(opts...)
	if err != nil {
		return nil, fmt.Errorf("builtin: github client: %w", err)
	}
	return client, nil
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
