package cli

import (
	"context"
	"io"

	"amr-workspace/internal/buildinfo"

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
		Use:           "amw",
		Version:       buildinfo.Version,
		Short:         "Manage multi-repository workspaces for coding agents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("amw {{.Version}}\n")
	root.AddCommand(newBindCommand(), newUnbindCommand(), newListCommand(false), newListCommand(true), newDoctorCommand(), newEditCommand(), newRemoveCommand())
	root.AddCommand(newUpgradeCommand(), newDocsCommand(), newCreateCommand(), newAddCommand(), newInitCommand(), newExcludeCommand(), newUpdateCommand(), newReorganizeCommand(), newCleanCommand(), newTagCommand(), newIntegrateCommand(), newSyncCommand(), newCloneCommand())
	return root
}
