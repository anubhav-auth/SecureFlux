package cli

import (
	"context"
	"fmt"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/audit"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Scan source database for PII",
	Long:  `Runs a read-only scan of the source database to identify potential PII (Emails, Credit Cards, SSNs). Works with any supported source adapter.`,
	Run: func(cmd *cobra.Command, args []string) {
		// 1. Setup Logging
		// Uses setupLogger from migrate.go
		setupLogger(viper.GetString("log_level"))

		// 2. Configuration
		sourceDSN := viper.GetString("source")
		if sourceDSN == "" {
			log.Fatal().Msg("Source DSN is required")
		}

		allowInsecure := viper.GetBool("allow_insecure")
		opts := make(map[string]string)
		if allowInsecure {
			opts["allow_insecure"] = "true"
		}

		// 3. Initialize Source Adapter (Hub-and-Spoke)
		src, err := adapter.GetSource(sourceDSN, opts)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to initialize source adapter")
		}
		defer src.Close()

		log.Info().Str("adapter", fmt.Sprintf("%T", src)).Msg("Starting Audit Scan")

		// 4. Run Inspector
		inspector := audit.NewInspector(src, maskDSN(sourceDSN))
		if err := inspector.Run(context.Background()); err != nil {
			log.Fatal().Err(err).Msg("Audit failed")
		}

		// 5. Generate Report
		outPath := "audit_report.json"
		if err := inspector.SaveReport(outPath); err != nil {
			log.Fatal().Err(err).Msg("Failed to save audit report")
		}

		log.Info().Str("path", outPath).Msg("Audit report generated successfully")
	},
}

func init() {
	rootCmd.AddCommand(auditCmd)
	auditCmd.Flags().String("source", "", "Source database DSN")
	auditCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS database connections")
}

// maskDSN is likely not in migrate.go, so we keep it here.
// If it creates a conflict later, we can move it to a shared util.
func maskDSN(dsn string) string {
	return "[REDACTED]"
}