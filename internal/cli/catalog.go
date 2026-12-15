package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"amr-workspace/internal/workspace"
	"github.com/spf13/cobra"
)

func newListCommand(status bool) *cobra.Command {
	options := workspace.ListOptions{Status: status}
	var jsonOutput bool
	command := &cobra.Command{
		Use: "list", Short: "List active repositories and their catalog metadata", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			entries, err := workspace.List(cmd.Context(), ".", options)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if jsonOutput {
				return json.NewEncoder(out).Encode(entries)
			}
			if len(entries) == 0 {
				_, err := fmt.Fprintln(out, "No repositories selected.")
				return err
			}
			table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			if status {
				fmt.Fprintln(table, "REPOSITORY\tPATH\tBRANCH\tSTATE\tDETAIL")
			} else {
				fmt.Fprintln(table, "REPOSITORY\tPATH\tSCOPE\tTAGS\tDESCRIPTION")
			}
			for _, entry := range entries {
				if status {
					fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", entry.Name, entry.Path, entry.Branch, entry.State, entry.Detail)
				} else {
					scope := "shared"
					if entry.Local {
						scope = "local"
					}
					if entry.Linked {
						scope += " (link)"
					}
					if entry.Excluded {
						scope += " (excluded)"
					}
					fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", entry.Name, entry.Path, scope, strings.Join(entry.Tags, ","), strings.Join(strings.Fields(entry.Description), " "))
				}
			}
			return table.Flush()
		},
	}
	if status {
		command.Use = "status"
		command.Short = "Show local Git branches and working tree state without fetching"
	}
	command.Flags().BoolVar(&jsonOutput, "json", false, "Print a JSON array")
	command.Flags().BoolVar(&options.All, "all", false, "Include excluded registrations without inspecting their files")
	command.Flags().StringSliceVar(&options.Tags, "tag", nil, "Select repositories by tag")
	return command
}

func newDoctorCommand() *cobra.Command {
	return &cobra.Command{Use: "doctor", Short: "Check workspace files, repositories and links without changing anything", Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			issues, err := workspace.Doctor(cmd.Context(), ".")
			if err != nil {
				return err
			}
			for _, issue := range issues {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "-", issue); err != nil {
					return err
				}
			}
			if len(issues) > 0 {
				return fmt.Errorf("workspace checks found %d issue(s)", len(issues))
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Workspace checks passed.")
			return err
		}}
}

func newRemoveCommand() *cobra.Command {
	var localOnly bool
	command := &cobra.Command{Use: "remove <repository>...", Short: "Unregister a repository without deleting files or excluding future discovery", Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repos, err := workspace.RemoveRepositories(".", args, localOnly)
			if err != nil {
				return err
			}
			for _, repo := range repos {
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), "Unregistered repository (files kept):", repo.Path); err != nil {
					return err
				}
			}
			return nil
		}}
	command.Flags().BoolVar(&localOnly, "local", false, "Remove only a personal registration, including a collision with a shared path")
	return command
}

func newEditCommand() *cobra.Command {
	var description, remote string
	command := &cobra.Command{Use: "edit <repository>", Short: "Change a catalog description or clone URL, preserving existing Git remotes", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var d, u *string
			if cmd.Flags().Changed("description") {
				d = &description
			}
			if cmd.Flags().Changed("url") {
				u = &remote
			}
			repo, err := workspace.EditRepository(".", args[0], d, u)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Updated registration:", repo.Path)
			return err
		}}
	command.Flags().StringVar(&description, "description", "", "Set or clear the description")
	command.Flags().StringVar(&remote, "url", "", "Set a shareable URL for future clones")
	command.MarkFlagsOneRequired("description", "url")
	return command
}
