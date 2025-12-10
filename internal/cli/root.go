package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "synq",
	Short: "Synq is a high-performance database migration tool",
	Long:  `Synq streams data between PostgreSQL and MySQL with automatic foreign key resolution.`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	// Add global flags here if needed in the future
}