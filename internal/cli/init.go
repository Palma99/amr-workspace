package cli

import (
	"fmt"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var options workspace.InitOptions
	command := &cobra.Command{
		Use:   "init [directory]",
		Short: "Initialize an existing directory and register its Git repositories",
		Long: "Initialize an existing directory without moving repositories.\n" +
			"Scan immediate subdirectories and repositories/ by default. Use --recursive to scan deeper.\n" +
			"Run again to discover new repositories and refresh the index from config.toml.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}
			root, err := workspace.Init(cmd.Context(), dir, options)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Initialized workspace:", root)
			return err
		},
	}
	command.Flags().BoolVar(&options.Recursive, "recursive", false, "Search nested directories, stopping at each Git repository")
	command.Flags().StringVar(&options.Name, "name", "", "Workspace name (defaults to the directory name)")
	return command
}
