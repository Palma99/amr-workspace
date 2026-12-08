package cli

import (
	"fmt"

	"amr-workspace/internal/buildinfo"
	"amr-workspace/internal/upgrade"
	"github.com/spf13/cobra"
)

func newUpgradeCommand() *cobra.Command {
	var checkOnly bool
	var repository string
	command := &cobra.Command{
		Use:   "upgrade",
		Short: "Upgrade amw to the latest stable release",
		Long: "Download the latest stable release for this system and verify its SHA-256 checksum.\n" +
			"Replace the current executable only after the new binary passes its version check.\n" +
			"Use --check to check without installing. No workspace or Go compiler is required.\n" +
			"Source builds must supply --repo OWNER/REPOSITORY; official builds embed their repository.\n" +
			"Update symbolic-link installations through their installer or package manager.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			result, err := upgrade.Run(cmd.Context(), upgrade.Options{Repository: repository, CurrentVersion: buildinfo.Version, CheckOnly: checkOnly})
			if err != nil {
				return err
			}
			if result.Updated {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Upgraded amw from %s to %s (%s).\n", result.CurrentVersion, result.LatestVersion, result.Path)
			} else if result.Available {
				installCommand := "amw upgrade"
				if repository != buildinfo.Repository {
					installCommand += " --repo " + repository
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "Upgrade available: %s → %s. Run %s to install.\n", result.CurrentVersion, result.LatestVersion, installCommand)
			} else {
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "No upgrade needed: installed %s; latest stable %s.\n", result.CurrentVersion, result.LatestVersion)
			}
			return err
		},
	}
	command.Flags().BoolVar(&checkOnly, "check", false, "Check for an upgrade without changing the executable")
	command.Flags().StringVar(&repository, "repo", buildinfo.Repository, "GitHub release repository in OWNER/REPOSITORY format")
	return command
}
