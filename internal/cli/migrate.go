package cli

import (
	"context"
	"log"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cfgFile   string
	sourceDSN string
	destDSN   string
)

var migrateCmd = &cobra.Command{
	Use:   "migrate",
	Short: "Run the database migration",
	Run: func(cmd *cobra.Command, args []string) {
		// 1. Bind flags to viper (so flags override config file)
		viper.BindPFlag("source", cmd.Flags().Lookup("source"))
		viper.BindPFlag("dest", cmd.Flags().Lookup("dest"))
		viper.BindPFlag("batch_size", cmd.Flags().Lookup("batch-size"))
		viper.BindPFlag("dlq_path", cmd.Flags().Lookup("dlq-path"))
		viper.BindPFlag("error_threshold", cmd.Flags().Lookup("threshold"))

		// 2. Load Config
		cfg, err := config.LoadConfig(cfgFile)
		if err != nil {
			log.Fatalf("Failed to load configuration: %v", err)
		}

		// 3. Validation
		if cfg.SourceDSN == "" {
			log.Fatal("Source DSN is required (use --source or config file)")
		}
		if cfg.DestDSN == "" {
			log.Fatal("Destination DSN is required (use --dest or config file)")
		}

		// 4. Run Orchestrator
		if err := orchestrator.Run(context.Background(), cfg); err != nil {
			log.Fatalf("Migration failed: %v", err)
		}
	},
}

func init() {
	rootCmd.AddCommand(migrateCmd)

	// Define Flags
	migrateCmd.Flags().StringVar(&cfgFile, "config", "", "config file (default is ./flux_config.yaml)")
	
	migrateCmd.Flags().String("source", "", "Source database DSN")
	migrateCmd.Flags().String("dest", "", "Destination database DSN")
	migrateCmd.Flags().Int("batch-size", 5000, "Number of rows per batch")
	migrateCmd.Flags().String("dlq-path", "failures.jsonl", "Path to Dead Letter Queue file")
	migrateCmd.Flags().Float64("threshold", 0.05, "Error threshold (0.0 - 1.0)")
}