package cli

import (
	"fmt"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newBindCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "bind <repository> <local-checkout>",
		Short: "Use an existing Git checkout for a shared repository in this copy",
		Long: "Create a link at the registered workspace path, or adopt an existing matching link.\n" +
			"The checkout path is relative to the current directory. Existing files are never replaced.\n" +
			"The binding is personal. Editing or updating the link affects the original checkout.",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := workspace.Bind(cmd.Context(), ".", args[0], args[1])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Bound locally:", path)
			return err
		},
	}
}

func newUnbindCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "unbind <repository>",
		Short: "Forget a personal binding and keep the shared entry, link and checkout",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := workspace.Unbind(".", args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Unbound %s. Move any existing link aside before running amw sync to clone here.\n", path)
			return err
		},
	}
}
