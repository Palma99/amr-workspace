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
		Use:   "add <repository-url-or-path>",
		Short: "Clone or link a repository and add it to the workspace index",
		Long: "Clone a repository, or use --link with a local repository path to create a symbolic link.\n" +
			"Repositories with a shareable remote URL go in config.toml; links and the others in config.local.toml.\nRun from the workspace directory or one of its subdirectories.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			path, err := workspace.Add(cmd.Context(), cwd, args[0], options)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Added repository:", path); err != nil {
				return err
			}
			if local, err := workspace.IsLocalRepository(cwd, path); err != nil || !local {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Registered in config.local.toml: only on this machine, not shared with the team.")
			return err
		},
	}
	command.Flags().StringVar(&options.Description, "description", "", "Brief description of the repository's purpose")
	command.Flags().BoolVar(&options.Link, "link", false, "Create a symbolic link to an existing local Git repository instead of cloning")
	command.Flags().BoolVar(&options.Local, "local", false, "Register only on this machine (config.local.toml), even with a shareable URL")
	command.Flags().StringSliceVar(&options.Tags, "tag", nil, "Tag the repository to group it with related ones (repeat or separate with commas)")
	return command
}
