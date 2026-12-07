package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"
	"github.com/spf13/cobra"
)

func newExcludeCommand() *cobra.Command {
	var remove bool
	command := &cobra.Command{
		Use:   "exclude <repository>",
		Short: "Exclude a repository from the workspace and future init scans",
		Long: "Persist an exclusion in config.toml and remove matching registrations from the index.\n" +
			"Repository files are preserved. Use a registered name or a workspace-relative path.\n" +
			"Paths also exclude descendants. Use --remove with the saved path, then run init to rediscover it.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			excluded, err := workspace.ExcludeRepository(cwd, args[0], remove)
			if err != nil {
				return err
			}
			if remove {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Exclusion removed (run init to rediscover):", excluded)
			} else {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Excluded repository:", excluded)
			}
			return err
		},
	}
	command.Flags().BoolVar(&remove, "remove", false, "Remove the exclusion for the given workspace-relative path")
	return command
}
