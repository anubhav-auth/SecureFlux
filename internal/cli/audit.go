package cli

import (
	"context"
	
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/audit"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Scan source database for PII",
	Long:  `Runs a read-only scan of the source database to identify potential PII (Emails, Credit Cards, SSNs).`,
	Run: func(cmd *cobra.Command, args []string) {
		bindFlags(cmd)
		setupLogger(viper.GetString("log_level"))

		sourceDSN := viper.GetString("source")
		if sourceDSN == "" {
			log.Fatal().Msg("Source DSN is required")
		}

		// Initialize Adapter (Only Postgres for v1 MVP, or generic detection)
		// Since v1 focused on Postgres source, we default to that, 
		// but we could inspect the DSN scheme if we wanted to be fancy.
		// FIX: Pass allow_insecure flag value
		src := adapter.NewPostgresAdapter(viper.GetBool("allow_insecure"))
		if err := src.Open(context.Background(), sourceDSN); err != nil {
			log.Fatal().Err(err).Msg("Failed to connect to source")
		}
		defer src.Close(context.Background())

		log.Info().Msg("Starting Audit Scan...")
		
		inspector := audit.NewInspector(src, maskDSN(sourceDSN))
		if err := inspector.Run(context.Background()); err != nil {
			log.Fatal().Err(err).Msg("Audit failed")
		}

		outPath := "audit_report.json"
		if err := inspector.SaveReport(outPath); err != nil {
			log.Fatal().Err(err).Msg("Failed to save audit report")
		}

		log.Info().Str("path", outPath).Msg("Audit report generated")
	},
}

func init() {
	rootCmd.AddCommand(auditCmd)
	auditCmd.Flags().String("source", "", "Source database DSN")
	// FIX: Add allow-insecure flag
	auditCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS database connections")
}

// Helper to reuse the redaction logic (duplicated for now, usually goes in a utils pkg)
func maskDSN(dsn string) string {
	return "[REDACTED]" 
}