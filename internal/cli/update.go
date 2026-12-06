package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newUpdateCommand() *cobra.Command {
	var options workspace.UpdateOptions
	command := &cobra.Command{
		Use:   "update",
		Short: "Pull updates for registered repositories without local changes",
		Long: "Update each registered repository with a fast-forward-only pull.\n" +
			"Skip repositories with local changes, ongoing Git operations, detached HEAD or no upstream.\n" +
			"Linked repositories update their original working copy. Failures do not stop the remaining repositories.\n" +
			"Use --tag to update only repositories with at least one of the given tags.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			counts := make(map[workspace.UpdateStatus]int)
			err = workspace.Update(cmd.Context(), cwd, options, func(result workspace.UpdateResult) error {
				counts[result.Status]++
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s (%s): %s\n", result.Status, result.Repository.Name, result.Repository.Path, result.Message)
				return err
			})
			if len(counts) == 0 {
				if err == nil {
					_, err = fmt.Fprintln(cmd.OutOrStdout(), "No repositories registered.")
				}
				return err
			}
			_, printErr := fmt.Fprintf(cmd.OutOrStdout(), "Updated: %d, unchanged: %d, skipped: %d, failed: %d\n",
				counts[workspace.UpdateUpdated], counts[workspace.UpdateUnchanged], counts[workspace.UpdateSkipped], counts[workspace.UpdateFailed])
			if err != nil {
				return err
			}
			return printErr
		},
	}
	command.Flags().StringSliceVar(&options.Tags, "tag", nil, "Update only repositories with this tag (repeat or separate with commas)")
	return command
}
