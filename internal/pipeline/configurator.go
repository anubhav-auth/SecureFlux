package pipeline

import (
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/config"
)

// PipelineConfig determines how the orchestrator runs the migration.
type PipelineConfig struct {
	DependencyStrategy string
	UseTransactions    bool
	ParallelResources  bool
	BatchSize          int
	Workers            int
}

type PipelineConfigurator struct {
	matcher adapter.CapabilityMatcher
}

func NewPipelineConfigurator() *PipelineConfigurator {
	return &PipelineConfigurator{
		matcher: adapter.CapabilityMatcher{},
	}
}

// Configure builds the execution plan based on capabilities and user config.
// It prioritizes user config overrides but defaults to capability-based safe defaults.
func (pc *PipelineConfigurator) Configure(src adapter.SourceCapabilities, dest adapter.DestinationCapabilities, userCfg *config.Config) PipelineConfig {
	plan := PipelineConfig{
		BatchSize: userCfg.BatchSize,
		Workers:   userCfg.Workers,
	}

	// 1. Determine Dependency Strategy
	// If user explicitly requests a strategy, use it (assumes user knows best)
	// Currently v1 config doesn't have a Strategy field, so we infer from v2 logic or defaults.
	// For now, we rely on capability derivation.
	if src.HasDependencies {
		plan.DependencyStrategy = "topological"
	} else {
		plan.DependencyStrategy = "alphabetical"
	}

	// 2. Transaction Logic
	// Always use transactions if supported, unless explicitly disabled (future feature)
	plan.UseTransactions = pc.matcher.SupportsTransactionalWrites(dest)

	// 3. Parallelism Logic
	// We can run resources (tables) in parallel ONLY IF:
	// a) Source supports parallel reads (doesn't lock the world)
	// b) There are NO cross-resource dependencies (FKs) that require ordering
	if src.SupportsParallelRead && !src.HasDependencies {
		plan.ParallelResources = true
	} else {
		plan.ParallelResources = false
	}

	// Safety fallback
	if plan.BatchSize <= 0 {
		plan.BatchSize = 5000
	}
	if plan.Workers <= 0 {
		plan.Workers = 1
	}

	return plan
}