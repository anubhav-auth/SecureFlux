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
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: cmd.OutOrStdout(), TimeFormat: time.TimeOnly})
		
		bindFlags(cmd)
		sourceDSN := viper.GetString("source")
		destDSN := viper.GetString("dest")
		allowInsecure := viper.GetBool("allow_insecure")
		requestedStrategy := viper.GetString("strategies.dependency") // Get mapped flag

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

		fmt.Print("Destination: Connecting... ")
		dest, err := adapter.GetDestination(destDSN, opts)
		if err != nil {
			fmt.Printf("FAIL\n  -> %v\n", err)
			return
		}
		defer dest.Close()
		fmt.Println("OK")

		fmt.Println("\nCompatibility Analysis:")
		matcher := adapter.CapabilityMatcher{}
		report := matcher.MatchCapabilities(src.Capabilities(), dest.Capabilities())

		// Determine Strategy
		strategy := "alphabetical"
		
		// If user explicitly provided a strategy (via flag or config), respect it.
		// Note: viper.GetString returns default "auto" if not set, or the value if set.
		if requestedStrategy != "" && requestedStrategy != "auto" {
			strategy = requestedStrategy
		} else if src.Capabilities().HasDependencies {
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
	validateCmd.Flags().String("source", "", "Source DSN")
	validateCmd.Flags().String("dest", "", "Destination DSN")
	validateCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS connections")
	// Added --strategy flag
	validateCmd.Flags().String("strategy", "auto", "Dependency resolution strategy (auto|topological|alphabetical|explicit|none)")
	viper.BindPFlag("strategies.dependency", validateCmd.Flags().Lookup("strategy"))
}