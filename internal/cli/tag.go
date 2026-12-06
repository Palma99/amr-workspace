package cli

import (
	"fmt"
	"os"
	"strings"

	"amr-workspace/internal/workspace"

	"github.com/spf13/cobra"
)

func newTagCommand() *cobra.Command {
	command := &cobra.Command{
		Use:   "tag",
		Short: "Group repositories with tags",
		Long: "Group related repositories with tags, such as backend or mobile.\n" +
			"Tags appear in the agents.md index and select repositories for update --tag.\n" +
			"Identify a repository by its name or by its workspace-relative path.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return cmd.Help() },
	}
	command.AddCommand(newTagChangeCommand("add", "Add tags to a repository"), newTagChangeCommand("remove", "Remove tags from a repository"), newTagListCommand())
	return command
}

func newTagChangeCommand(use, short string) *cobra.Command {
	return &cobra.Command{
		Use:   use + " <repository> <tag>...",
		Long:  short + ". Separate tags with spaces or commas; they are stored in lowercase.",
		Short: short,
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			var tags []string
			for _, arg := range args[1:] {
				tags = append(tags, strings.Split(arg, ",")...)
			}
			change := workspace.TagChange{Add: tags}
			if use == "remove" {
				change = workspace.TagChange{Remove: tags}
			}
			repo, err := workspace.TagRepository(cwd, args[0], change)
			if err != nil {
				return err
			}
			result := "none"
			if len(repo.Tags) > 0 {
				result = strings.Join(repo.Tags, ", ")
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "Tags for %s (%s): %s\n", repo.Name, repo.Path, result)
			return err
		},
	}
}

func newTagListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List tags and their repositories",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			groups, untagged, err := workspace.ListTags(cwd)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if len(groups) == 0 {
				_, err = fmt.Fprintln(out, "No tags defined.")
				return err
			}
			for _, group := range groups {
				if _, err := fmt.Fprintf(out, "%s: %s\n", group.Tag, repositoryNames(group.Repositories)); err != nil {
					return err
				}
			}
			if len(untagged) > 0 {
				_, err = fmt.Fprintf(out, "(untagged): %s\n", repositoryNames(untagged))
			}
			return err
		},
	}
}

func repositoryNames(repos []workspace.Repository) string {
	names := make([]string, len(repos))
	for i, repo := range repos {
		names[i] = repo.Name
	}
	return strings.Join(names, ", ")
}
