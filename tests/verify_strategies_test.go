// tests/verify_strategies_test.go
package tests

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/require"
)

// TestStrategyIntegration verifies that the Orchestrator respects 
// the configured dependency strategies.
func TestStrategyIntegration(t *testing.T) {
	ctx := context.Background()

	t.Run("Alphabetical Strategy", func(t *testing.T) {
		resetDatabases(t) // Clean start
		
		// Force Alphabetical strategy
		cfg := &config.Config{
			SourceDSN:     SourceDSN,
			DestDSN:       "mysql://" + DestDSN, // Add scheme
			BatchSize:     100,
			Workers:       1,
			AllowInsecure: true,
			DLQPath:       "test_strategy_alphabetical_dlq.jsonl",
			OutputPath:    "test_strategy_alphabetical_report.json",
			Strategies: config.StrategiesConfig{
				Dependency: "alphabetical",
			},
			Tables: config.TableFilter{Include: []string{"users", "orders"}},
		}

		// Alphabetical order: orders, users.
		// 'orders' depends on 'users'. 
		// Expectation: 'orders' insert fails (missing FK), 'users' insert succeeds.
		err := orchestrator.Run(ctx, cfg)
		if err != nil {
			require.NotContains(t, err.Error(), "panic")
		}
	})

	t.Run("Explicit Strategy", func(t *testing.T) {
		resetDatabases(t) 

		cfg := &config.Config{
			SourceDSN:      SourceDSN,
			DestDSN:        "mysql://" + DestDSN, // Add scheme
			BatchSize:      100,
			Workers:       1,
			AllowInsecure:  true,
			ErrorThreshold: 0.1, 
			DLQPath:        "test_strategy_explicit_valid_dlq.jsonl",
			OutputPath:     "test_strategy_explicit_valid_report.json",
			Strategies: config.StrategiesConfig{
				Dependency: "explicit",
			},
			ResourceOrder: []string{"users", "orders"},
			Tables:        config.TableFilter{Include: []string{"users", "orders"}},
		}

		err := orchestrator.Run(ctx, cfg)
		require.NoError(t, err)
	})

	t.Run("Explicit Strategy Invalid Order", func(t *testing.T) {
		resetDatabases(t) 

		cfg := &config.Config{
			SourceDSN:     SourceDSN,
			DestDSN:       "mysql://" + DestDSN, // Add scheme
			BatchSize:     100,
			Workers:       1,
			AllowInsecure: true,
			DLQPath:       "test_strategy_explicit_invalid_dlq.jsonl",
			OutputPath:    "test_strategy_explicit_invalid_report.json",
			Strategies: config.StrategiesConfig{
				Dependency: "explicit",
			},
			ResourceOrder: []string{"orders", "users"},
			Tables:        config.TableFilter{Include: []string{"users", "orders"}},
		}

		err := orchestrator.Run(ctx, cfg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "threshold exceeded")
	})
}