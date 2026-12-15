package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newInitCommand() *cobra.Command {
	var options workspace.InitOptions
	var withDescriptions bool
	command := &cobra.Command{
		Use:   "init [directory]",
		Short: "Initialize an existing directory and register its Git repositories",
		Long: "Initialize an existing directory without moving repositories.\n" +
			"Always overwrite AGENTS.md. Keep team instructions in agents.custom.md.\n" +
			"Scan immediate subdirectories and repositories/ by default. Use --recursive to scan deeper.\n" +
			"Run again to discover new repositories and refresh the index from config.toml.\n" + integrationHelp(),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := "."
			if len(args) > 0 {
				dir = args[0]
			}
			initOptions := options
			initOptions.ReportIntegration = integrationReporter(cmd)
			initOptions.ReportSkippedLink = func(path, reason string) error {
				_, err := fmt.Fprintf(cmd.ErrOrStderr(), "Skipped link %s: %s\n", path, reason)
				return err
			}
			if withDescriptions {
				reader := bufio.NewReader(cmd.InOrStdin())
				initOptions.Describe = func(repo workspace.Repository) (string, error) {
					if repo.Description != "" {
						if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Current description for %s: %s\n", repo.Name, repo.Description); err != nil {
							return "", err
						}
					}
					if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Description for %s (%s) [Enter for placeholder]: ", repo.Name, repo.Path); err != nil {
						return "", err
					}
					return readDescription(cmd.Context(), reader)
				}
			}
			root, err := workspace.Init(cmd.Context(), dir, initOptions)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Initialized workspace:", root)
			return err
		},
	}
	command.Flags().BoolVar(&options.Adopt, "adopt", false, "Explicitly adopt a legacy AMW config.toml without an identifier")
	command.Flags().BoolVar(&options.IncludeLinks, "include-links", false, "Register existing Git symlinks in place, sharing portable origins and keeping targets local")
	command.Flags().BoolVar(&options.Recursive, "recursive", false, "Search nested directories, stopping at each Git repository")
	command.Flags().StringArrayVar(&options.Exclude, "exclude", nil, "Persistently exclude a workspace-relative repository path (repeatable)")
	command.Flags().StringVar(&options.Name, "name", "", "Workspace name (defaults to the directory name)")
	command.Flags().StringSliceVar(&options.Integrations, "integrate", nil, "Agent tools whose instruction files load AGENTS.md: "+integrationList())
	command.Flags().BoolVar(&withDescriptions, "with-descriptions", false, "Prompt for each discovered repository's description (empty uses the index placeholder)")
	return command
}

func readDescription(ctx context.Context, reader *bufio.Reader) (string, error) {
	line, err := readInputLine(ctx, reader)
	if err != nil {
		return "", fmt.Errorf("read description (send an empty line to use the placeholder): %w", err)
	}
	return line, nil
}

func readInputLine(ctx context.Context, reader *bufio.Reader) (string, error) {
	type result struct {
		line string
		err  error
	}
	read := make(chan result, 1)
	go func() {
		line, err := reader.ReadString('\n')
		read <- result{line: line, err: err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case response := <-read:
		if errors.Is(response.err, io.EOF) && len(response.line) > 0 {
			return strings.TrimSpace(response.line), nil
		}
		if response.err != nil {
			return "", response.err
		}
		return strings.TrimSpace(response.line), nil
	}
}
