package cli

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/planner"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var planCmd = &cobra.Command{
	Use:   "plan",
	Short: "Analyze source and recommend migration strategy",
	Long:  `Performs a read-only analysis of the source database to recommend optimal batch size, workers, and hardware requirements.`,
	Run: func(cmd *cobra.Command, args []string) {
		bindFlags(cmd)
		sourceDSN := viper.GetString("source")
		destDSN := viper.GetString("dest")
		allowInsecure := viper.GetBool("allow_insecure")

		if sourceDSN == "" {
			fmt.Println("Error: --source is required for planning.")
			os.Exit(1)
		}

		fmt.Println("\nAnalyzing Source Database...")
		fmt.Println("---------------------------")

		opts := make(map[string]string)
		if allowInsecure {
			opts["allow_insecure"] = "true"
		}

		src, err := adapter.GetSource(sourceDSN, opts)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to initialize source adapter")
		}
		defer src.Close()

		ctx := context.Background()
		resources, err := src.DiscoverResources(ctx)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to discover resources")
		}

		// Apply table filters (include/exclude)
		allTableNames := make([]string, len(resources))
		for i, r := range resources {
			allTableNames[i] = r.Name
		}

		include, _ := cmd.Flags().GetStringSlice("include")
		exclude, _ := cmd.Flags().GetStringSlice("exclude")

		selectedNames := filterTablesForPlan(allTableNames, include, exclude)
		if len(selectedNames) == 0 {
			fmt.Println("No tables matched the filter criteria.")
			return
		}

		var totalRows int64
		var totalWeightedSize int64
		var processedTables int

		for _, name := range selectedNames {
			fmt.Printf("  - Sampling %s... ", name)
			est, err := src.EstimateResourceSize(ctx, name)
			if err != nil {
				fmt.Printf("SKIP (%v)\n", err)
				continue
			}
			fmt.Printf("OK (%d rows)\n", est.RowCount)

			totalRows += est.RowCount
			totalWeightedSize += est.RowCount * est.AvgRowSize
			processedTables++
		}

		if processedTables == 0 {
			fmt.Println("\nCould not gather estimates for any tables.")
			return
		}

		avgRowSize := int64(0)
		if totalRows > 0 {
			avgRowSize = totalWeightedSize / totalRows
		}

		isSQLite := strings.HasPrefix(destDSN, "sqlite://")

		estimator := planner.NewEstimator(totalRows, avgRowSize, isSQLite)
		report := estimator.Calculate()

		// Get user-provided values for comparison
		userWorkers, _ := cmd.Flags().GetInt("workers")
		userBatch, _ := cmd.Flags().GetInt("batch-size")

		fmt.Println("\nMigration Plan Report")
		fmt.Println("=====================")
		fmt.Printf("Tables to Migrate:    %d\n", processedTables)
		fmt.Printf("Total Row Count:      %d\n", report.TotalRows)
		fmt.Printf("Average Row Size:     %s\n", formatBytesPlan(report.AvgRowSize))

		fmt.Println("\nRecommended Configuration")
		fmt.Println("-------------------------")
		
		batchStr := fmt.Sprintf("%d", report.BatchSize)
		if userBatch > 0 && userBatch != report.BatchSize {
			batchStr = fmt.Sprintf("%d (Current: %d)", report.BatchSize, userBatch)
		}
		fmt.Printf("Batch Size: %s\n", batchStr)

		workerStr := fmt.Sprintf("%d", report.Workers)
		if isSQLite && userWorkers > 1 {
			workerStr = fmt.Sprintf("1 (Current: %d) <-- WARNING: SQLite destination, 1 worker recommended", userWorkers)
		} else if userWorkers > 0 && userWorkers != report.Workers {
			workerStr = fmt.Sprintf("%d (Current: %d)", report.Workers, userWorkers)
		}
		fmt.Printf("Workers:    %s\n", workerStr)

		fmt.Println("\nResource Requirements")
		fmt.Println("---------------------")
		fmt.Printf("Estimated RAM: %s\n", report.RequiredRAM)
		fmt.Printf("Estimated CPU: %d+ Cores\n", report.RequiredCPU)

		fmt.Println("\nPerformance Projection")
		fmt.Println("----------------------")
		fmt.Printf("Estimated Duration: %s\n", report.EstimatedTime)

		fmt.Println("\nNote: Recommendations are based on architectural heuristics and average data payloads.")
	},
}

func init() {
	rootCmd.AddCommand(planCmd)
	planCmd.Flags().String("source", "", "Source DSN")
	planCmd.Flags().String("dest", "", "Destination DSN (for dialect-specific recommendations)")
	planCmd.Flags().Bool("allow-insecure", false, "Allow non-TLS connections")
	planCmd.Flags().StringSlice("include", []string{}, "Tables to include (glob patterns)")
	planCmd.Flags().StringSlice("exclude", []string{}, "Tables to exclude (glob patterns)")
	
	// Add comparison flags
	planCmd.Flags().Int("batch-size", 0, "Number of rows per batch to compare")
	planCmd.Flags().Int("workers", 0, "Number of workers to compare")
}

func filterTablesForPlan(allTables []string, include []string, exclude []string) []string {
	var selected []string
	if len(include) > 0 {
		for _, table := range allTables {
			matched := false
			for _, pattern := range include {
				if match, _ := filepath.Match(pattern, table); match {
					matched = true
					break
				}
			}
			if matched {
				selected = append(selected, table)
			}
		}
	} else {
		selected = allTables
	}

	if len(exclude) > 0 {
		var finalSelection []string
		for _, table := range selected {
			excluded := false
			for _, pattern := range exclude {
				if match, _ := filepath.Match(pattern, table); match {
					excluded = true
					break
				}
			}
			if !excluded {
				finalSelection = append(finalSelection, table)
			}
		}
		return finalSelection
	}
	return selected
}

func formatBytesPlan(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}
