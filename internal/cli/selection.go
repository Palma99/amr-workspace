package cli

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"

	"amr-workspace/internal/workspace"
	"github.com/spf13/cobra"
)

func repositorySelector(cmd *cobra.Command) func([]workspace.Repository) ([]string, error) {
	return func(repos []workspace.Repository) ([]string, error) {
		if len(repos) == 0 {
			return nil, nil
		}
		out := cmd.OutOrStdout()
		reader := bufio.NewReader(cmd.InOrStdin())
		for {
			if _, err := fmt.Fprintf(out, "Include all %d workspace repositories? [Y/n]: ", len(repos)); err != nil {
				return nil, err
			}
			answer, err := readInputLine(cmd.Context(), reader)
			if err != nil {
				return nil, fmt.Errorf("read repository selection: %w", err)
			}
			switch strings.ToLower(answer) {
			case "", "y", "yes":
				return nil, nil
			case "n", "no":
			default:
				continue
			}
			break
		}
		for i, repo := range repos {
			if _, err := fmt.Fprintf(out, "%d. %s (%s) — %s [tags: %s]\n", i+1, repo.Name, repo.Path, repo.Description, strings.Join(repo.Tags, ", ")); err != nil {
				return nil, err
			}
		}
		for {
			if _, err := fmt.Fprint(out, "Numbers to exclude (comma-separated; 'all' excludes all; Enter includes all): "); err != nil {
				return nil, err
			}
			answer, err := readInputLine(cmd.Context(), reader)
			if err != nil {
				return nil, fmt.Errorf("read repository selection: %w", err)
			}
			excluded, err := parseRepositorySelection(answer, repos)
			if err != nil {
				if _, printErr := fmt.Fprintln(out, err); printErr != nil {
					return nil, printErr
				}
				continue
			}
			if _, err := fmt.Fprintf(out, "Selected %d of %d repositories. Exclusions apply only to this copy.\n", len(repos)-len(excluded), len(repos)); err != nil {
				return nil, err
			}
			return excluded, nil
		}
	}
}

func parseRepositorySelection(answer string, repos []workspace.Repository) ([]string, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return nil, nil
	}
	var excluded []string
	if strings.EqualFold(answer, "all") {
		for _, repo := range repos {
			excluded = append(excluded, repo.Path)
		}
		return excluded, nil
	}
	seen := make(map[int]bool)
	for _, field := range strings.Split(answer, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil || n < 1 || n > len(repos) {
			return nil, fmt.Errorf("invalid repository number %q: choose between 1 and %d", field, len(repos))
		}
		if !seen[n] {
			excluded = append(excluded, repos[n-1].Path)
			seen[n] = true
		}
	}
	return excluded, nil
}
