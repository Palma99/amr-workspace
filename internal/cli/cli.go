package cli

import (
	"context"
	"io"

	"github.com/spf13/cobra"
)

func Run(ctx context.Context, args []string, out io.Writer) error {
	root := newRootCommand()
	root.SetOut(out)
	root.SetErr(out)
	// An empty, non-nil slice prevents Cobra from falling back to os.Args.
	root.SetArgs(append([]string{}, args...))
	return root.ExecuteContext(ctx)
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "amr-workspace",
		Short:         "Manage multi-repository workspaces for coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newDocsCommand(), newCreateCommand(), newAddCommand(), newInitCommand(), newExcludeCommand(), newUpdateCommand(), newReorganizeCommand(), newCleanCommand(), newTagCommand(), newIntegrateCommand(), newSyncCommand(), newCloneCommand())
	return root
}
