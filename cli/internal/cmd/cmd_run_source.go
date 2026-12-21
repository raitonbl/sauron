package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"


	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
)

const (
	sourceLocal = "local"
	sourceGit   = "git"
)

// What `sauron run -d` or `--git` reads, from the flags that say where.
type runSource struct {
	kind    string
	ref     string
	subPath string
}

// A Git source's flags; every refusal is a usage error: it comes before the application runs.
func (s runSource) check(uri string) error {
	if reasons := projectservice.RefProblems(s.ref); len(reasons) > 0 {
		return fmt.Errorf("--ref %q: %s", s.ref, strings.Join(reasons, "; "))
	}
	if reasons := projectservice.SubPathProblems(s.subPath); len(reasons) > 0 {
		return fmt.Errorf("--path %q: %s", s.subPath, strings.Join(reasons, "; "))
	}
	return checkURI(uri)
}

// The URI is never quoted when it holds credentials: nothing may echo them.
func checkURI(uri string) error {
	reasons := projectservice.URIProblems(uri)
	switch {
	case len(reasons) == 0:
		return nil
	case projectservice.HasUserinfo(uri):
		return fmt.Errorf("<uri>: %s", strings.Join(reasons, "; "))
	}
	return fmt.Errorf("<uri> %q: %s", uri, strings.Join(reasons, "; "))
}


// A .feature file given as the local target selects only that file, which the project (its folder) does not say.
func (s runSource) selection(target string) []string {
	if s.kind == sourceLocal && strings.HasSuffix(target, model.FeatureExtension) {
		return []string{filepath.Base(target)}
	}
	return nil
}

type openLocalFunc func(path string, cfg config.Configuration) (*service.ProjectSource, error)

type openGitFunc func(ctx context.Context, cfg config.Configuration, uri, ref, subPath string) (*service.ProjectSource, error)

// A failed Close comes after the project was read, so it is a failure (exit status 1), not a refusal (2).
func closeSource(cfg config.Configuration, src *service.ProjectSource, err error) error {
	return errors.Join(err, asErrored(maskBeforeGraph(cfg, src.Close())))
}

// Opens what the run reads, before its graph exists: the project's values reach the configuration first.
// The caller closes it.
func (s runSource) open(ctx context.Context, cfg config.Configuration, target string, local openLocalFunc, git openGitFunc) (*service.ProjectSource, error) {
	if s.kind == sourceGit {
		return git(ctx, cfg, target, s.ref, s.subPath)
	}
	return local(target, cfg)
}
