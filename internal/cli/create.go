package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newCreateCommand() *cobra.Command {
	var integrations []string
	command := &cobra.Command{
		Use:   "create <workspace-name>",
		Short: "Create a new workspace",
		Long:  "Create a new workspace.\n" + integrationHelp(),
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			path, err := workspace.CreateWith(cwd, args[0], workspace.InitOptions{
				Integrations: integrations, ReportIntegration: integrationReporter(cmd),
			})
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Created workspace:", path)
			return err
		},
	}
	command.Flags().StringSliceVar(&integrations, "integrate", nil, "Agent tools whose instruction files load agents.md: "+integrationList())
	return command
}
