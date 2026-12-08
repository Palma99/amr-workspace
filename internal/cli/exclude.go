package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"
	"github.com/spf13/cobra"
)

func newExcludeCommand() *cobra.Command {
	var remove, local bool
	command := &cobra.Command{
		Use:   "exclude <repository>",
		Short: "Exclude a repository from the workspace and future init scans",
		Long: "Persist an exclusion in config.toml and remove matching registrations from the index.\n" +
			"Repository files are preserved. Use a registered name or a workspace-relative path.\n" +
			"Use --local for an exact, personal exclusion in config.local.toml, even before the path is registered or exists.\n" +
			"Local paths are relative to the workspace root; init skips those directories.\n" +
			"After --local --remove, run sync for registered repositories or init to discover unregistered ones.\n" +
			"Shared paths also exclude descendants. Use --remove with the saved path, then run init to rediscover it.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			exclude := workspace.ExcludeRepository
			if local {
				exclude = workspace.ExcludeLocalRepository
			}
			excluded, err := exclude(cwd, args[0], remove)
			if err != nil {
				return err
			}
			if remove && local {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Local exclusion removed (run sync to restore or init to discover):", excluded)
			} else if remove {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Exclusion removed (run init to rediscover):", excluded)
			} else {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Excluded repository:", excluded)
			}
			return err
		},
	}
	command.Flags().BoolVar(&local, "local", false, "Exclude only in this copy, preserving the shared catalog and repository files")
	command.Flags().BoolVar(&remove, "remove", false, "Remove the exclusion for the given workspace-relative path")
	return command
}
