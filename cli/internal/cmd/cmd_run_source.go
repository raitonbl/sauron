package cmd

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/execution/model"
	"github.com/raitonbl/sauron/cli/internal/execution/service"
	projectservice "github.com/raitonbl/sauron/cli/internal/project/service"
)

const (
	sourceLocal = "local"
	sourceGit   = "git"
)

// What `sauron run` reads, from the flags that say where.
type runSource struct {
	kind      string
	ref       string
	subPath   string
	scenarios []string
}

func (s *runSource) bind(flags *pflag.FlagSet) {
	flags.StringVar(&s.kind, "type", sourceLocal, "what <path|uri> is: local (a folder or a .feature file) or git (a repository URI)")
	flags.StringVar(&s.ref, "ref", "", "with --type git: the branch, tag or commit to run; the added project's ref when one is reused, else main")
	flags.StringVar(&s.subPath, "sub-path", "", "with --type git: the folder of the repository that holds the feature files, '/' separated")
	flags.StringArrayVar(&s.scenarios, "scenario", nil, "a <file>.feature, or <folder>/<file>.feature for a file one folder down, either one followed by :<name> for its scenarios of that name, repeatable; every scenario runs without it")
}

// Every refusal is a usage error: it comes before the application runs.
func (s runSource) check(target string) error {
	switch s.kind {
	case sourceLocal, sourceGit:
	default:
		return fmt.Errorf("--type %q: local or git", s.kind)
	}
	if s.kind == sourceLocal {
		if s.ref != "" {
			return errors.New("--ref takes --type git")
		}
		if s.subPath != "" {
			return errors.New("--sub-path takes --type git")
		}
	}
	if reasons := projectservice.RefProblems(s.ref); len(reasons) > 0 {
		return fmt.Errorf("--ref %q: %s", s.ref, strings.Join(reasons, "; "))
	}
	if reasons := projectservice.SubPathProblems(s.subPath); len(reasons) > 0 {
		return fmt.Errorf("--sub-path %q: %s", s.subPath, strings.Join(reasons, "; "))
	}
	if s.kind == sourceGit {
		if err := checkURI(target); err != nil {
			return err
		}
	}
	return s.checkScenarios(target)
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

func (s runSource) checkScenarios(target string) error {
	for _, entry := range s.scenarios {
		selection, err := model.ParseSelection([]string{entry})
		if err != nil {
			return fmt.Errorf("--scenario %q: %w", entry, err)
		}
		if s.kind != sourceLocal || !strings.HasSuffix(target, model.FeatureExtension) {
			continue
		}
		for file := range selection {
			if file != filepath.Base(target) {
				return fmt.Errorf("--scenario %q: names a file other than %s", entry, target)
			}
		}
	}
	return nil
}

// A .feature file given as the local target selects only that file, which the project (its folder) does not say.
func (s runSource) selection(target string) []string {
	if s.kind == sourceLocal && len(s.scenarios) == 0 && strings.HasSuffix(target, model.FeatureExtension) {
		return []string{filepath.Base(target)}
	}
	return s.scenarios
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
