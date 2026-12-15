package cli

import (
	"fmt"
	"os"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
	"golang.org/x/term"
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
	command.Flags().BoolVar(&options.DryRun, "dry-run", false, "Preview changes without writing files, cloning or pulling")
	command.Flags().BoolVar(&options.Update, "update", false, "Also pull present repositories with a fast-forward, like update")
	return command
}

func newCloneCommand() *cobra.Command {
	var options workspace.CloneOptions
	var all, interactive bool
	command := &cobra.Command{
		Use:   "clone <workspace-url> [directory]",
		Short: "Clone a team workspace and select its repositories",
		Long: "Clone a workspace repository shared by the team, then run sync in it:\n" +
			"clone its repositories and create the agent integration files.\n" +
			"In a terminal, choose all repositories or exclude some for this copy only.\n" +
			"Use --all to skip selection, --exclude for persistent local exclusions, or --interactive to force a prompt.\n" +
			"Without a terminal, all repositories are included unless --exclude is provided.\n" +
			"The --tag filter applies only to this clone; it does not persist the selection.",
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
			cloneOptions := options
			input, terminal := cmd.InOrStdin().(*os.File)
			terminal = terminal && term.IsTerminal(int(input.Fd()))
			if interactive || (terminal && !all && len(options.Exclude) == 0 && len(options.Tags) == 0) {
				cloneOptions.Select = repositorySelector(cmd)
			}
			var root string
			err = runSync(cmd, options.SyncOptions, func(syncOptions workspace.SyncOptions) error {
				cloneOptions.SyncOptions = syncOptions
				root, err = workspace.Clone(cmd.Context(), cwd, args[0], directory, cloneOptions)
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
	addSyncFlags(command, &options.SyncOptions)
	command.Flags().BoolVar(&all, "all", false, "Include all repositories without prompting")
	command.Flags().BoolVar(&interactive, "interactive", false, "Prompt for the local repository selection")
	command.Flags().StringArrayVar(&options.Exclude, "exclude", nil, "Repository name or exact path to exclude in this copy (repeatable)")
	command.MarkFlagsMutuallyExclusive("all", "interactive", "exclude")
	command.MarkFlagsMutuallyExclusive("interactive", "tag")
	command.MarkFlagsMutuallyExclusive("all", "tag")
	return command
}

func addSyncFlags(command *cobra.Command, options *workspace.SyncOptions) {
	command.Flags().IntVar(&options.Jobs, "jobs", 1, "Maximum concurrent repositories")
	command.Flags().StringSliceVar(&options.Tags, "tag", nil, "Only repositories with this tag (repeat or separate with commas)")
}

// runSync prints each result and a summary around a sync operation.
func runSync(cmd *cobra.Command, options workspace.SyncOptions, run func(workspace.SyncOptions) error) error {
	if options.Jobs < 1 {
		return fmt.Errorf("--jobs must be positive")
	}
	out := cmd.OutOrStdout()
	if options.DryRun {
		if _, err := fmt.Fprintln(out, "Dry run: no files changed. AGENTS.md would be refreshed after synchronization."); err != nil {
			return err
		}
		options.ReportFile = func(name string) error { _, err := fmt.Fprintln(out, "would create or update", name); return err }
	}
	counts := make(map[workspace.SyncStatus]int)
	options.Report = func(result workspace.SyncResult) error {
		counts[result.Status]++
		_, err := fmt.Fprintf(out, "%s %s (%s): %s\n", result.Status, result.Repository.Name, result.Repository.Path, result.Message)
		return err
	}
	options.ReportIntegration = integrationReporter(cmd)
	if options.DryRun {
		options.ReportIntegration = func(r workspace.IntegrationResult) error {
			_, err := fmt.Fprintf(out, "integration preview %s: %s\n", r.File, r.Action)
			return err
		}
	}
	err := run(options)
	if options.DryRun {
		_, printErr := fmt.Fprintf(out, "Planned: %d, present: %d, skipped: %d, failed: %d\n", counts[workspace.SyncPlanned], counts[workspace.SyncPresent], counts[workspace.SyncSkipped], counts[workspace.SyncFailed])
		if err != nil {
			return err
		}
		return printErr
	}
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
