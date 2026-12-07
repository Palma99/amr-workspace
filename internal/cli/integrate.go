package cli

import (
	"fmt"
	"os"
	"strings"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newIntegrateCommand() *cobra.Command {
	var options workspace.IntegrateOptions
	var list bool
	command := &cobra.Command{
		Use:   "integrate [tool]...",
		Short: "Make agent tools load the AGENTS.md index",
		Long: "Enable agent tools so that their instruction file at the workspace root loads AGENTS.md.\n" +
			integrationHelp() + "\n" +
			"Existing instruction files keep their content: only a marked block is added or removed.\n" +
			"Without arguments, re-create the files of the enabled tools. Use --list to show them.",
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if list {
				if len(args) > 0 || len(options.Disable) > 0 {
					return fmt.Errorf("--list cannot be combined with other changes")
				}
				infos, err := workspace.Integrations(cwd)
				if err != nil {
					return err
				}
				for _, info := range infos {
					state := "disabled"
					if info.Enabled {
						state = "enabled"
					}
					if _, err := fmt.Fprintf(out, "%s %s (%s): %s\n", state, info.Name, info.File, info.Tools); err != nil {
						return err
					}
				}
				return nil
			}
			options.Enable = args
			reported := false
			report := integrationReporter(cmd)
			err = workspace.Integrate(cmd.Context(), cwd, options, func(result workspace.IntegrationResult) error {
				reported = true
				return report(result)
			})
			if err == nil && !reported {
				_, err = fmt.Fprintln(out, "No integrations enabled. Available: "+integrationList())
			}
			return err
		},
	}
	command.Flags().StringSliceVar(&options.Disable, "remove", nil, "Disable tools and remove their amr-workspace block or link")
	command.Flags().BoolVar(&list, "list", false, "List supported tools and whether they are enabled")
	return command
}

func integrationList() string {
	return strings.Join(workspace.IntegrationNames(), ", ")
}

func integrationHelp() string {
	return "Agent tool integrations: agents (AGENTS.md), claude (CLAUDE.md), gemini (GEMINI.md)."
}

func integrationReporter(cmd *cobra.Command) func(workspace.IntegrationResult) error {
	return func(result workspace.IntegrationResult) error {
		_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s (%s): %s\n", result.Action, result.File, result.Name, result.Message)
		return err
	}
}
