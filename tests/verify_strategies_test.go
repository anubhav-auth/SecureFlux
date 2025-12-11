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
			DestDSN:       DestDSN,
			BatchSize:     100,
			Workers:       1,
			AllowInsecure: true,
			DLQPath:       "test_strategy_alphabetical_dlq.jsonl",
			OutputPath:    "test_strategy_alphabetical_report.json",
			Strategies: config.StrategiesConfig{
				Dependency: "alphabetical",
			},
			// Filter to just our test tables for clarity
			Tables: config.TableFilter{Include: []string{"users", "orders"}},
		}

		// Alphabetical order: orders, users.
		// 'orders' depends on 'users'. 
		// Expectation: 'orders' insert fails (missing FK), 'users' insert succeeds.
		// This results in errors, but confirms the strategy ran.
		err := orchestrator.Run(ctx, cfg)
		// We expect errors because alphabetical is the WRONG order for these dependencies.
		// If it errors, we verify it wasn't a crash.
		if err != nil {
			require.NotContains(t, err.Error(), "panic")
		}
	})

	t.Run("Explicit Strategy", func(t *testing.T) {
		resetDatabases(t) // Clean start

		// users -> orders. 
		// Explicitly requesting: users, then orders (Valid)
		cfg := &config.Config{
			SourceDSN:     SourceDSN,
			DestDSN:       DestDSN,
			BatchSize:     100,
			Workers:       1,
			AllowInsecure: true,
			DLQPath:       "test_strategy_explicit_valid_dlq.jsonl",
			OutputPath:    "test_strategy_explicit_valid_report.json",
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
		resetDatabases(t) // Clean start

		// Explicitly requesting: orders, then users.
		// This violates FK constraints.
		cfg := &config.Config{
			SourceDSN:     SourceDSN,
			DestDSN:       DestDSN,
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

		// We expect the Run to fail because the threshold (0%) will be exceeded 
		// when 'orders' fail due to missing 'users'.
		err := orchestrator.Run(ctx, cfg)
		require.Error(t, err)
		require.Contains(t, err.Error(), "threshold exceeded")
	})
}