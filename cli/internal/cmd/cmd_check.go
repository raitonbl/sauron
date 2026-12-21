package cmd

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"go.uber.org/fx"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	appusecase "github.com/raitonbl/sauron/cli/internal/app/usecase"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	"github.com/raitonbl/sauron/cli/internal/execution/integration/runtime"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

var (
	errInvalidFeatures = errors.New("one or more feature files are invalid")
	errCheckWhich      = errors.New("check takes one of -p <project> or -d <directory>")
)

func newCheckCmd(build config.BuildInfo, o options) *cobra.Command {
	var (
		flags        readFlags
		project, dir string
		tests        []string
	)
	c := &cobra.Command{
		Use:   "check",
		Short: "Check a project's feature files without running them: one of Sauron's home with -p, or a folder or feature file with -d",
		Long: "Check a project's feature files without running them, and exit with status 1 when one is invalid.\n\n" +
			"With -p it asks the running Sauron to check a project of its home. With -d it checks a folder or a feature " +
			"file in this process, with no server and nothing in Sauron's home: it calls no Git host or engine and needs " +
			"no credential, so it is safe to run in CI.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) (err error) {
			if (project == "") == (dir == "") {
				return errCheckWhich
			}
			if project != "" {
				return flags.run(c, build, []components.Format{components.FormatTable}, func(ctx context.Context, r *reader) error {
					return checkProject(ctx, r, client.Validate{Project: project, Scenario: tests})
				})
			}
			cfg, err := flags.config.load(build, config.EngineSelected, runtime.CommitMessageRenders)
			if err != nil {
				return err
			}
			source := runSource{kind: sourceLocal}
			src, err := source.open(c.Context(), cfg, dir, o.openLocal, nil)
			if err != nil {
				return asFailure(maskBeforeGraph(cfg, err))
			}
			defer func() { err = closeSource(cfg, src, err) }()
			return validate(c.Context(), flags.output.writer(c.OutOrStdout()), build, cfg, executionusecase.ValidateRequest{Source: src, Scenario: checkSelection(tests, source.selection(dir))})
		},
	}
	flags.bind(c, build)
	flags.config.bindEngine(c.Flags())
	bindProject(c, &project)
	c.Flags().StringVarP(&dir, "dir", "d", "", "a project folder, or one feature file, anywhere on disk")
	bindTests(c, &tests)
	return c
}

// Asks the server to check a project of its home, and prints the verdict as -d does.
func checkProject(ctx context.Context, r *reader, req client.Validate) error {
	raw, err := r.client.Validate(ctx, req)
	if err != nil {
		return err
	}
	var result executionusecase.ValidateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	return printValidation(r.out, &result)
}

func validate(ctx context.Context, out io.Writer, build config.BuildInfo, cfg config.Configuration, req executionusecase.ValidateRequest, opts ...fx.Option) error {
	return asErrored(execute(ctx, build, cfg, func(ctx context.Context, uc appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult]) error {
		return validateWith(ctx, out, uc, req)
	}, fx.Options(newFxOption(), fx.Options(opts...))))
}

func validateWith(ctx context.Context, out io.Writer, uc appusecase.UseCase[executionusecase.ValidateRequest, *executionusecase.ValidateResult], req executionusecase.ValidateRequest) error {
	result, err := uc.Execute(ctx, req)
	if err != nil {
		return err
	}
	return printValidation(out, result)
}

// The verdict, then one line per problem; an invalid project is a failure.
func printValidation(out io.Writer, result *executionusecase.ValidateResult) error {
	if err := components.WriteValidation(out, result); err != nil {
		return err
	}
	if !result.Valid() {
		return asFailure(errInvalidFeatures)
	}
	return nil
}

// The -t entries, else the feature file -d names.
func checkSelection(tests, file []string) []string {
	if len(tests) > 0 {
		return tests
	}
	return file
}
