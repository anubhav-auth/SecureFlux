package cli

import (
	"fmt"
	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Print the version number of Synq",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("Synq v0.5.0 (Phase 5: CLI & Config)")
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}