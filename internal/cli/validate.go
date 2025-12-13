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
		out := cmd.OutOrStdout()
		log.Logger = log.Output(zerolog.ConsoleWriter{Out: out, TimeFormat: time.TimeOnly})
		
		bindFlags(cmd)
		sourceDSN := viper.GetString("source")
		destDSN := viper.GetString("dest")
		allowInsecure := viper.GetBool("allow_insecure")
		requestedStrategy := viper.GetString("strategies.dependency")

		if sourceDSN == "" || destDSN == "" {
			fmt.Fprintln(out, "Error: --source and --dest are required.")
			return
		}

		fmt.Fprintln(out, "\nRunning Validation...")
		fmt.Fprintln(out, "---------------------")

		opts := make(map[string]string)
		if allowInsecure {
			opts["allow_insecure"] = "true"
		}

		fmt.Fprint(out, "Source: Connecting... ")
		src, err := adapter.GetSource(sourceDSN, opts)
		if err != nil {
			fmt.Fprintf(out, "FAIL\n  -> %v\n", err)
			return
		}
		defer src.Close()
		fmt.Fprintln(out, "OK")

		fmt.Fprint(out, "Source: Discovering resources... ")
		resources, err := src.DiscoverResources(context.Background())
		if err != nil {
			fmt.Fprintf(out, "FAIL\n  -> %v\n", err)
			return
		}
		fmt.Fprintf(out, "OK (%d resources found)\n", len(resources))

		fmt.Fprint(out, "Destination: Connecting... ")
		dest, err := adapter.GetDestination(destDSN, opts)
		if err != nil {
			fmt.Fprintf(out, "FAIL\n  -> %v\n", err)
			return
		}
		defer dest.Close()
		fmt.Fprintln(out, "OK")

		fmt.Fprintln(out, "\nCompatibility Analysis:")
		matcher := adapter.CapabilityMatcher{}
		report := matcher.MatchCapabilities(src.Capabilities(), dest.Capabilities())

		// Determine Strategy
		strategy := "alphabetical"
		if requestedStrategy != "" && requestedStrategy != "auto" {
			strategy = requestedStrategy
		} else if src.Capabilities().HasDependencies {
			strategy = "topological"
		}
		fmt.Fprintf(out, "  - Dependency Strategy: %s\n", strategy)

		if len(report.Warnings) > 0 {
			for _, w := range report.Warnings {
				fmt.Fprintf(out, "  - [WARNING] %s\n", w)
			}
		} else {
			fmt.Fprintln(out, "  - No compatibility issues detected.")
		}

		fmt.Fprintln(out, "\nValidation Complete. Ready to migrate.")
	},
}

func init() {
	rootCmd.AddCommand(validateCmd)
	validateCmd.Flags().String("source", "", "Source DSN")
	validateCmd.Flags().String("dest", "", "Destination DSN")
	validateCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS connections")
	validateCmd.Flags().String("strategy", "auto", "Dependency resolution strategy (auto|topological|alphabetical|explicit|none)")
	viper.BindPFlag("strategies.dependency", validateCmd.Flags().Lookup("strategy"))
}