package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newAddCommand() *cobra.Command {
	var options workspace.AddOptions
	command := &cobra.Command{
		Use:   "add <repository-url>",
		Short: "Clone a repository and add it to the workspace index",
		Long:  "Clone a repository and add it to the workspace index.\nRun from the workspace directory or one of its subdirectories.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			path, err := workspace.Add(cmd.Context(), cwd, args[0], options)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Added repository:", path)
			return err
		},
	}
	command.Flags().StringVar(&options.Description, "description", "", "Brief description of the repository's purpose")
	return command
}
