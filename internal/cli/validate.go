// internal/cli/validate.go
package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var validateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Run pre-flight validation checks",
	Long:  `Validates connectivity, schema availability, and compatibility between source and destination without migrating data.`,
	Run: func(cmd *cobra.Command, args []string) {
		// Setup minimalist logging for validation output
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: cmd.OutOrStdout(), TimeFormat: time.TimeOnly})
		
		// Ensure flags are bound if called directly (dry-run reuses this)
		bindFlags(cmd)
		sourceDSN := viper.GetString("source")
		destDSN := viper.GetString("dest")
		allowInsecure := viper.GetBool("allow_insecure")

		if sourceDSN == "" || destDSN == "" {
			fmt.Println("Error: --source and --dest are required.")
			return
		}

		fmt.Println("\nRunning Validation...")
		fmt.Println("---------------------")

		opts := make(map[string]string)
		if allowInsecure {
			opts["allow_insecure"] = "true"
		}

		// 1. Validate Source
		fmt.Print("Source: Connecting... ")
		src, err := adapter.GetSource(sourceDSN, opts)
		if err != nil {
			fmt.Printf("FAIL\n  -> %v\n", err)
			return
		}
		defer src.Close()
		fmt.Println("OK")

		fmt.Print("Source: Discovering resources... ")
		resources, err := src.DiscoverResources(context.Background())
		if err != nil {
			fmt.Printf("FAIL\n  -> %v\n", err)
			return
		}
		fmt.Printf("OK (%d resources found)\n", len(resources))

		// 2. Validate Destination
		fmt.Print("Destination: Connecting... ")
		dest, err := adapter.GetDestination(destDSN, opts)
		if err != nil {
			fmt.Printf("FAIL\n  -> %v\n", err)
			return
		}
		defer dest.Close()
		fmt.Println("OK")

		// 3. Pipeline Capability Check
		fmt.Println("\nCompatibility Analysis:")
		matcher := adapter.CapabilityMatcher{}
		report := matcher.MatchCapabilities(src.Capabilities(), dest.Capabilities())

		// Determine Strategy
		strategy := "alphabetical"
		if src.Capabilities().HasDependencies {
			strategy = "topological"
		}
		fmt.Printf("  - Dependency Strategy: %s\n", strategy)

		if len(report.Warnings) > 0 {
			for _, w := range report.Warnings {
				fmt.Printf("  - [WARNING] %s\n", w)
			}
		} else {
			fmt.Println("  - No compatibility issues detected.")
		}

		fmt.Println("\nValidation Complete. Ready to migrate.")
	},
}

func init() {
	rootCmd.AddCommand(validateCmd)
	// Flags duplicated from migrate for standalone usage
	validateCmd.Flags().String("source", "", "Source DSN")
	validateCmd.Flags().String("dest", "", "Destination DSN")
	validateCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS connections")
}