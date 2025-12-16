// internal/cli/dry_run.go
package cli

import (
	"fmt"
	"github.com/spf13/cobra"
)

var dryRunCmd = &cobra.Command{
	Use:   "dry-run",
	Short: "Simulate a migration without writing data",
	Long:  `Performs a dry run of the migration process. Connects to DBs and checks capabilities. (Currently an alias for validate).`,
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Fprintln(cmd.OutOrStdout(), "Starting Dry Run (Simulation Mode)...")
		validateCmd.Run(cmd, args)
	},
}

func init() {
	rootCmd.AddCommand(dryRunCmd)
	dryRunCmd.Flags().AddFlagSet(validateCmd.Flags())
}