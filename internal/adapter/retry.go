package adapter

import (
	"context"
	"fmt"
	"time"

	"github.com/rs/zerolog/log"
)

// withRetry attempts an operation with exponential backoff (1s, 2s, 4s, 8s).
// Returns nil if successful, or the last error if all attempts fail.
func withRetry(ctx context.Context, opName string, op func() error) error {
	backoffs := []time.Duration{1 * time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	var err error

	for i, wait := range backoffs {
		if err = op(); err == nil {
			return nil // Success
		}

		// Check if context is cancelled before waiting
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		log.Warn().
			Err(err).
			Str("operation", opName).
			Msgf("Attempt %d failed. Retrying in %v...", i+1, wait)

		select {
		case <-time.After(wait):
			continue
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	// Final attempt (or failure)
	return op()
}