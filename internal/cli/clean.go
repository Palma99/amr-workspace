package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newCleanCommand() *cobra.Command {
	var options workspace.CleanOptions
	command := &cobra.Command{
		Use:   "clean",
		Short: "Remove AMR workspace files while keeping projects",
		Long: "Remove config.toml and generated content from agents.md, preserving custom instructions.\n" +
			"Remove empty agents/, docs/ and repositories/ directories; keep projects, links and other content.\n" +
			"Run from the workspace root. Use --dry-run to preview without changing files.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			counts := make(map[workspace.CleanAction]int)
			err = workspace.Clean(cmd.Context(), cwd, options, func(result workspace.CleanResult) error {
				counts[result.Action]++
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s: %s\n", result.Action, result.Path, result.Message)
				return err
			})
			if err != nil {
				return err
			}
			if options.DryRun {
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Dry run: no files changed.")
			} else {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Removed: %d, updated: %d, kept: %d\n", counts[workspace.CleanRemove], counts[workspace.CleanUpdate], counts[workspace.CleanKeep])
			}
			return err
		},
	}
	command.Flags().BoolVar(&options.DryRun, "dry-run", false, "Preview cleanup without changing files")
	return command
}
