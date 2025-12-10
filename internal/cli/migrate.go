package cli

import (
	"context"
	"os"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile   string
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Run the database migration",
	Run: func(cmd *cobra.Command, args []string) {
		// 1. Setup Logging (Phase 7)
		logLevel := viper.GetString("log_level")
		setupLogger(logLevel)

		// 2. Load Config
		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to load configuration")
		}

		// 3. Bind Flags to Config
		bindFlags(cmd)

		// 4. Validation
		if cfg.SourceDSN == "" {
			log.Fatal().Msg("Source DSN is required (use --source or config file)")
		}
		if cfg.DestDSN == "" {
			log.Fatal().Msg("Destination DSN is required (use --dest or config file)")
		}

		// 5. Run Orchestrator
		if err := orchestrator.Run(context.Background(), cfg); err != nil {
			log.Fatal().Err(err).Msg("Migration failed")
		}
	},
}

func setupLogger(level string) {
	// Configure global zerolog
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	
	// Default to console writer for human-readability in CLI, 
	// unless user specifically wants pure JSON (could be a flag, but for now we follow nice CLI output)
	// However, PRD says "JSON format to stderr". To strictly follow PRD:
	// log.Logger = log.Output(os.Stderr)
	// But usually for CLIs, ConsoleWriter is preferred during dev. 
	// Let's stick to the standard behavior:
	// If the user didn't ask for "json" output specifically (implied by NFR-O01), 
	// we might want ConsoleWriter. 
	// For strictly complying with "Structured logging JSON format to stderr" (NFR-O01), we use the default writer.
	
	// Set Level
	switch level {
	case "debug":
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case "warn":
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case "error":
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

func bindFlags(cmd *cobra.Command) {
	viper.BindPFlag("source", cmd.Flags().Lookup("source"))
	viper.BindPFlag("dest", cmd.Flags().Lookup("dest"))
	viper.BindPFlag("batch_size", cmd.Flags().Lookup("batch-size"))
	viper.BindPFlag("dlq_path", cmd.Flags().Lookup("dlq-path"))
	viper.BindPFlag("error_threshold", cmd.Flags().Lookup("threshold"))
	viper.BindPFlag("output", cmd.Flags().Lookup("output"))
	viper.BindPFlag("quiet", cmd.Flags().Lookup("quiet"))
	viper.BindPFlag("log_level", cmd.Flags().Lookup("log-level"))
}

func init() {
	rootCmd.AddCommand(migrateCmd)

	migrateCmd.Flags().StringVar(&cfgFile, "config", "", "config file (default is ./flux_config.yaml)")
	
	migrateCmd.Flags().String("source", "", "Source database DSN")
	migrateCmd.Flags().String("dest", "", "Destination database DSN")
	migrateCmd.Flags().Int("batch-size", 5000, "Number of rows per batch")
	migrateCmd.Flags().String("dlq-path", "failures.jsonl", "Path to Dead Letter Queue file")
	migrateCmd.Flags().Float64("threshold", 0.05, "Error threshold (0.0 - 1.0)")
	
	// Phase 7 Flags
	migrateCmd.Flags().String("output", "migration_report.json", "Summary report output path")
	migrateCmd.Flags().Bool("quiet", false, "Suppress progress output")
	migrateCmd.Flags().String("log-level", "info", "Log level (debug, info, warn, error)")
}