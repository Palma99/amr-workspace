package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newReorganizeCommand() *cobra.Command {
	var options workspace.ReorganizeOptions
	command := &cobra.Command{
		Use:   "reorganize",
		Short: "Move registered repositories into repositories/",
		Long: "Move standalone Git repositories into repositories/ and update the workspace index.\n" +
			"Use --dry-run to preview moves and conflicts without changing files.\n" +
			"Worktrees, submodules and symbolic links are kept in place. Run from the workspace root.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			counts := make(map[workspace.ReorganizeStatus]int)
			err = workspace.Reorganize(cmd.Context(), cwd, options, func(result workspace.ReorganizeResult) error {
				counts[result.Status]++
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s: %s -> %s (%s)\n", result.Status, result.Repository.Name, result.Repository.Path, result.Destination, result.Message)
				return err
			})
			if len(counts) == 0 {
				if err == nil {
					_, err = fmt.Fprintln(cmd.OutOrStdout(), "No repositories to reorganize.")
				}
				return err
			}
			_, printErr := fmt.Fprintf(cmd.OutOrStdout(), "Planned: %d, moved: %d, unchanged: %d, skipped: %d, blocked: %d\n",
				counts[workspace.ReorganizePlanned], counts[workspace.ReorganizeMoved], counts[workspace.ReorganizeUnchanged], counts[workspace.ReorganizeSkipped], counts[workspace.ReorganizeBlocked])
			if options.DryRun {
				if _, dryErr := fmt.Fprintln(cmd.OutOrStdout(), "Dry run: no files changed."); printErr == nil {
					printErr = dryErr
				}
			}
			if err != nil {
				return err
			}
			return printErr
		},
	}
	command.Flags().BoolVar(&options.DryRun, "dry-run", false, "Preview moves and conflicts without changing files")
	return command
}
