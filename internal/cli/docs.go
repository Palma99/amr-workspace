package cli

import (
	"bufio"
	"fmt"
	"os"
	"strings"

	"amr-workspace/internal/workspace"
	"github.com/spf13/cobra"
)

func newDocsCommand() *cobra.Command {
	command := &cobra.Command{Use: "docs", Aliases: []string{"doc"}, Short: "Manage the workspace documentation index"}
	command.AddCommand(newDocsAddCommand(), &cobra.Command{
		Use: "remove <path>", Short: "Unregister documentation without deleting the file", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path, err := workspace.RemoveDocumentation(".", args[0])
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Unregistered document (file kept):", path)
			return err
		},
	})
	return command
}

func newDocsAddCommand() *cobra.Command {
	var description string
	command := &cobra.Command{
		Use:   "add [path]",
		Short: "Register a document and its description in the agent index",
		Long: "Register a file under the workspace's docs/ directory and regenerate AGENTS.md.\n" +
			"Create an empty file and missing parent directories if needed; preserve existing file contents.\n" +
			"Paths are relative to docs/ (an optional docs/ prefix is accepted), even from subdirectories.\n" +
			"Omitted path and description are requested interactively. For scripts, supply a path and --description.\n" +
			"Registering the same path again updates its description. Metadata is shared in config.toml.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			if _, err := workspace.Find(cwd); err != nil {
				return err
			}
			if err := cmd.Context().Err(); err != nil {
				return err
			}
			reader := bufio.NewReader(cmd.InOrStdin())
			reference := ""
			if len(args) > 0 {
				reference = args[0]
			} else {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), "Documentation file (relative to docs/): "); err != nil {
					return err
				}
				reference, err = readInputLine(cmd.Context(), reader)
				if err != nil {
					return fmt.Errorf("read documentation path (or supply a path argument): %w", err)
				}
			}
			value := description
			if !cmd.Flags().Changed("description") {
				if _, err := fmt.Fprint(cmd.OutOrStdout(), "Description (when should an agent read this document?): "); err != nil {
					return err
				}
				value, err = readInputLine(cmd.Context(), reader)
				if err != nil {
					return fmt.Errorf("read documentation description (or use --description): %w", err)
				}
			}
			if strings.TrimSpace(value) == "" {
				return fmt.Errorf("documentation description is required")
			}
			document, err := workspace.AddDocumentation(cmd.Context(), cwd, reference, value)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Registered documentation: %s — %s\n", document.Path, document.Description)
			return err
		},
	}
	command.Flags().StringVar(&description, "description", "", "Explain the document's contents and when an agent should read it")
	return command
}
