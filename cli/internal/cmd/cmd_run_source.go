package cmd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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

	featureSuffix = ".feature"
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
	flags.StringVar(&s.subPath, "path", "", "with --type git: the folder of the repository that holds the feature files, '/' separated")
	flags.StringArrayVar(&s.scenarios, "scenario", nil, "a <file>.feature, or <file>.feature:<name> for the scenarios of that name, repeatable; every scenario runs without it")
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
			return errors.New("--path takes --type git")
		}
	}
	if strings.HasPrefix(s.ref, "-") {
		return fmt.Errorf("--ref %q: must not start with -", s.ref)
	}
	if s.subPath != "" && !fs.ValidPath(s.subPath) {
		return fmt.Errorf("--path %q: a relative path inside the repository", s.subPath)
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
	if strings.HasPrefix(uri, "-") {
		return fmt.Errorf("<uri> %q: must not start with -", uri)
	}
	if hasUserinfo(uri) {
		return errors.New("<uri>: credentials go in git's credential helper, not in the URI")
	}
	return nil
}

func (s runSource) checkScenarios(target string) error {
	for _, entry := range s.scenarios {
		selection, err := model.ParseSelection([]string{entry})
		if err != nil {
			return fmt.Errorf("--scenario %q: %w", entry, err)
		}
		if s.kind != sourceLocal || !strings.HasSuffix(target, featureSuffix) {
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
	if s.kind == sourceLocal && len(s.scenarios) == 0 && strings.HasSuffix(target, featureSuffix) {
		return []string{filepath.Base(target)}
	}
	return s.scenarios
}

type openLocalFunc func(path string, cfg config.Configuration) (*service.ProjectSource, error)

type openGitFunc func(ctx context.Context, cfg config.Configuration, uri, ref, subPath string) (*service.ProjectSource, error)

// Opens what the run reads, before its graph exists: the project's values reach the configuration first.
// The caller closes it.
func (s runSource) open(ctx context.Context, cfg config.Configuration, target string, local openLocalFunc, git openGitFunc) (*service.ProjectSource, error) {
	if local == nil {
		local = projectservice.OpenLocal
	}
	if git == nil {
		git = projectservice.OpenGit
	}
	if s.kind == sourceGit {
		return git(ctx, cfg, target, s.ref, s.subPath)
	}
	return local(target, cfg)
}

// Looks at the authority without url.Parse: git hands a URI that fails to parse to curl, which still sends the credentials.
func hasUserinfo(uri string) bool {
	scheme, rest, ok := strings.Cut(uri, "://")
	if !ok || !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https") {
		return false
	}
	authority, _, _ := strings.Cut(rest, "/")
	authority, _, _ = strings.Cut(authority, "?")
	authority, _, _ = strings.Cut(authority, "#")
	return strings.Contains(authority, "@")
}
