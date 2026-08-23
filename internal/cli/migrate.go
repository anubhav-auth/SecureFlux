// internal/cli/migrate.go
package cli

import (
	"context"
	"os"
	"os/signal" // NEW
	"syscall"   // NEW

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile string
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Run the database migration",
	Run: func(cmd *cobra.Command, args []string) {
		bindFlags(cmd)

		logLevel := viper.GetString("log_level")
		if viper.GetBool("quiet") {
			logLevel = "error"
		}
		setupLogger(logLevel)

		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to load configuration")
		}

		if cfg.SourceDSN == "" {
			log.Fatal().Msg("Source DSN is required (use --source or config file)")
		}
		if cfg.DestDSN == "" {
			log.Fatal().Msg("Destination DSN is required (use --dest or config file)")
		}

		// Create a context that is cancelled when SIGINT or SIGTERM is received.
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		if err := orchestrator.Run(ctx, cfg); err != nil {
			// If the error is due to the context being cancelled (graceful shutdown)
			if ctx.Err() == context.Canceled {
				log.Info().Msg("Migration cancelled by user/signal, exiting cleanly")
				return
			}
			log.Fatal().Err(err).Msg("Migration failed")
		}
	},
}

func setupLogger(level string) {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})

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
	// AUDIT FIX #28: binding errors were silently discarded — a missing flag
	// would leave viper bound to a nil lookup and panic later at read time.
	binds := [][2]string{
		{"source", "source"},
		{"dest", "dest"},
		{"batch_size", "batch-size"},
		{"dlq_path", "dlq-path"},
		{"error_threshold", "threshold"},
		{"output", "output"},
		{"quiet", "quiet"},
		{"log_level", "log-level"},
		{"allow_insecure", "allow-insecure"},
		{"strategies.dependency", "strategy"},
		{"auto_create_schema", "auto-create-schema"},
	}
	for _, b := range binds {
		flag := cmd.Flags().Lookup(b[1])
		if flag == nil {
			log.Fatal().Str("flag", b[1]).Msg("required flag not registered on command")
		}
		if err := viper.BindPFlag(b[0], flag); err != nil {
			log.Fatal().Err(err).Str("key", b[0]).Msg("failed to bind pflag")
		}
	}
}

func init() {
	rootCmd.AddCommand(migrateCmd)

	migrateCmd.Flags().StringVar(&cfgFile, "config", "", "config file (default is ./flux_config.yaml)")

	migrateCmd.Flags().String("source", "", "Source database DSN")
	migrateCmd.Flags().String("dest", "", "Destination database DSN")
	migrateCmd.Flags().Int("batch-size", 5000, "Number of rows per batch")
	migrateCmd.Flags().String("dlq-path", "failures.jsonl", "Path to Dead Letter Queue file")
	migrateCmd.Flags().Float64("threshold", 0.05, "Error threshold (0.0 - 1.0)")

	migrateCmd.Flags().String("output", "migration_report.json", "Summary report output path")
	migrateCmd.Flags().Bool("quiet", false, "Suppress progress output")
	migrateCmd.Flags().String("log-level", "info", "Log level (debug, info, warn, error)")
	migrateCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS database connections")
	migrateCmd.Flags().String("strategy", "auto", "Dependency resolution strategy (auto|topological|alphabetical|explicit|none)")
	migrateCmd.Flags().Bool("auto-create-schema", false, "Automatically create destination tables if they don't exist")
}
