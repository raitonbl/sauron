package cmd

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/raitonbl/sauron/cli/internal/app/config"
	"github.com/raitonbl/sauron/cli/internal/cmd/client"
	"github.com/raitonbl/sauron/cli/internal/cmd/components"
	executionusecase "github.com/raitonbl/sauron/cli/internal/execution/usecase"
)

func newAddCmd(build config.BuildInfo) *cobra.Command {
	c := &cobra.Command{
		Use:   "add",
		Short: "Add a project to a running Sauron",
		Args:  cobra.NoArgs,
	}
	c.AddCommand(newAddProjectCmd(build))
	return c
}

func newAddProjectCmd(build config.BuildInfo) *cobra.Command {
	var (
		flags readFlags
		req   client.AddProject
	)
	c := &cobra.Command{
		Use:     "project <name> <uri>",
		Aliases: []string{"proj"},
		Short:   "Clone a Git project into Sauron's home, then check its files",
		Long: "Clone a Git project into Sauron's home, then check its files, as the web app's Add project does.\n\n" +
			"Git access uses what the machine already has: its credential helpers and SSH configuration. A URI with a " +
			"user or a password in it is refused.",
		Args: cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			req.Name, req.URI = args[0], args[1]
			return flags.run(c, build, []components.Format{components.FormatTable}, func(ctx context.Context, r *reader) error {
				return addProject(ctx, r, req)
			})
		},
	}
	flags.bind(c, build)
	c.Flags().StringVar(&req.Ref, "ref", "", "the branch, tag or commit to read (default main)")
	c.Flags().StringVar(&req.SubPath, "path", "", "the project's folder in the repository, / separated (default its root)")
	c.Flags().StringVar(&req.Description, "description", "", "what the project checks, at most 280 characters")
	c.Flags().StringArrayVar(&req.Tags, "tag", nil, "a tag of the project; repeat it, at most 5")
	return c
}

// Adds the project, then checks it: an invalid project is added all the same, and the line says so.
func addProject(ctx context.Context, r *reader, req client.AddProject) error {
	if _, err := fmt.Fprintf(r.errOut, "Cloning %s at %s...\n", req.URI, cmp.Or(req.Ref, "main")); err != nil {
		return asErrored(fmt.Errorf("print: %w", err))
	}
	if _, err := r.client.AddProject(ctx, req); err != nil {
		return err
	}
	if err := printDone(r, "project", req.Name, "added"); err != nil {
		return err
	}
	raw, err := r.client.Validate(ctx, client.Validate{Project: req.Name})
	if err != nil {
		return err
	}
	var result executionusecase.ValidateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	files, scenarios := 0, 0
	for _, f := range result.Feature {
		if f.NumberOfScenarios > 0 {
			files++
			scenarios += f.NumberOfScenarios
		}
	}
	line := "Checked " + strconv.Itoa(files) + " files: " + result.State + ", " + strconv.Itoa(scenarios) + " scenarios\n"
	if !result.Valid() {
		line = "Checked " + strconv.Itoa(files) + " files: INVALID; see sauron check -p " + req.Name + "\n"
	}
	if _, err := fmt.Fprint(r.out, line); err != nil {
		return asErrored(fmt.Errorf("print: %w", err))
	}
	return nil
}
