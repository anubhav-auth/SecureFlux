package cli

import (
	"context"
	"fmt"
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/audit"
	"github.com/anubhav-auth/synq/internal/dsn"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Scan source database for PII",
	Long:  `Runs a read-only scan of the source database to identify potential PII (Emails, Credit Cards, SSNs). Works with any supported source adapter.`,
	Run: func(cmd *cobra.Command, args []string) {
		// 1. Bind Flags to Viper (Crucial Step!)
		viper.BindPFlag("source", cmd.Flags().Lookup("source"))
		viper.BindPFlag("allow_insecure", cmd.Flags().Lookup("allow-insecure"))

		// 2. Setup Logging
		// Uses the shared setupLogger from migrate.go (same package)
		setupLogger(viper.GetString("log_level"))

		// 3. Configuration
		sourceDSN := viper.GetString("source")
		if sourceDSN == "" {
			log.Fatal().Msg("Source DSN is required")
		}

		allowInsecure := viper.GetBool("allow_insecure")
		opts := make(map[string]string)
		if allowInsecure {
			opts["allow_insecure"] = "true"
		}

		// 4. Initialize Source Adapter (Hub-and-Spoke)
		src, err := adapter.GetSource(sourceDSN, opts)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to initialize source adapter")
		}
		defer src.Close()

		log.Info().Str("adapter", fmt.Sprintf("%T", src)).Msg("Starting Audit Scan")

		// AUDIT FIX #29: bound the audit scan — context.Background() with no
		// timeout could hang forever on a wedged connection.
		auditCtx, cancelAudit := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancelAudit()

		// 5. Run Inspector
		inspector := audit.NewInspector(src, maskDSN(sourceDSN))
		if err := inspector.Run(auditCtx); err != nil {
			log.Fatal().Err(err).Msg("Audit failed")
		}

		// 6. Generate Report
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

// AUDIT FIX #32: delegates to dsn.Mask, which hides credentials while
// keeping scheme/host/db visible (the old no-op always returned "[REDACTED]").
func maskDSN(raw string) string {
	return dsn.Mask(raw)
}