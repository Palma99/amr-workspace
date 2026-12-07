package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newSyncCommand() *cobra.Command {
	var options workspace.SyncOptions
	command := &cobra.Command{
		Use:   "sync",
		Short: "Clone missing repositories and refresh workspace files",
		Long: "Make this working copy match the workspace configuration, for example after a git pull.\n" +
			"Clone missing repositories, re-create missing local links, and refresh AGENTS.md, .gitignore\n" +
			"and agent integration files. Existing repositories are never moved or deleted.\n" +
			"Use --update to also pull repositories that are present, and --tag to select repositories.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			return runSync(cmd, options, func(options workspace.SyncOptions) error {
				return workspace.Sync(cmd.Context(), cwd, options)
			})
		},
	}
	addSyncFlags(command, &options)
	command.Flags().BoolVar(&options.Update, "update", false, "Also pull present repositories with a fast-forward, like update")
	return command
}

func newCloneCommand() *cobra.Command {
	var options workspace.SyncOptions
	command := &cobra.Command{
		Use:   "clone <workspace-url> [directory]",
		Short: "Clone a team workspace and all its repositories",
		Long: "Clone a workspace repository shared by the team, then run sync in it:\n" +
			"clone its repositories and create the agent integration files.\n" +
			"Use --tag to clone only the repositories of some areas; run sync later for the rest.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			directory := ""
			if len(args) > 1 {
				directory = args[1]
			}
			var root string
			err = runSync(cmd, options, func(options workspace.SyncOptions) error {
				root, err = workspace.Clone(cmd.Context(), cwd, args[0], directory, options)
				return err
			})
			if root != "" {
				if _, printErr := fmt.Fprintln(cmd.OutOrStdout(), "Workspace:", root); err == nil {
					err = printErr
				}
			}
			return err
		},
	}
	addSyncFlags(command, &options)
	return command
}

func addSyncFlags(command *cobra.Command, options *workspace.SyncOptions) {
	command.Flags().StringSliceVar(&options.Tags, "tag", nil, "Only repositories with this tag (repeat or separate with commas)")
}

// runSync prints each result and a summary around a sync operation.
func runSync(cmd *cobra.Command, options workspace.SyncOptions, run func(workspace.SyncOptions) error) error {
	out := cmd.OutOrStdout()
	counts := make(map[workspace.SyncStatus]int)
	options.Report = func(result workspace.SyncResult) error {
		counts[result.Status]++
		_, err := fmt.Fprintf(out, "%s %s (%s): %s\n", result.Status, result.Repository.Name, result.Repository.Path, result.Message)
		return err
	}
	options.ReportIntegration = integrationReporter(cmd)
	err := run(options)
	if len(counts) == 0 {
		if err == nil {
			_, err = fmt.Fprintln(out, "No repositories to synchronize.")
		}
		return err
	}
	_, printErr := fmt.Fprintf(out, "Cloned: %d, linked: %d, present: %d, updated: %d, unchanged: %d, skipped: %d, failed: %d\n",
		counts[workspace.SyncCloned], counts[workspace.SyncLinked], counts[workspace.SyncPresent], counts[workspace.SyncUpdated],
		counts[workspace.SyncUnchanged], counts[workspace.SyncSkipped], counts[workspace.SyncFailed])
	if err != nil {
		return err
	}
	return printErr
}
