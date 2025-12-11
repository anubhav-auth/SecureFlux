package pipeline

import (
	"context"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
)

type Transformer struct {
	mappings map[string][]config.Transformation
	workers  int
}

func NewTransformer(mappings []config.TableMapping, workers int) *Transformer {
	rules := make(map[string][]config.Transformation)
	for _, m := range mappings {
		rules[m.Table] = m.Transformations
	}
	
	// Ensure at least one worker
	if workers < 1 {
		workers = 1
	}

	return &Transformer{
		mappings: rules,
		workers:  workers,
	}
}

func (t *Transformer) Start(ctx context.Context, input <-chan *types.Batch) <-chan *types.Batch {
	out := make(chan *types.Batch)
	var wg sync.WaitGroup

	// Launch worker pool
	for i := 0; i < t.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for batch := range input {
				// Pass through error batches immediately
				if batch.Error != nil {
					select {
					case out <- batch:
					case <-ctx.Done():
						return
					}
					continue
				}

				// Apply transformations if rules exist for this table
				// Note: map reads are concurrent-safe, writes are not.
				// Since we only read t.mappings, this is safe.
				// Batch modification happens on unique batch instances owned by this worker.
				if rules, ok := t.mappings[batch.TableName]; ok {
					t.applyTransformations(batch, rules)
				}

				select {
				case out <- batch:
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	// Monitor routine to close output channel when all workers finish
	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}

func (t *Transformer) applyTransformations(batch *types.Batch, rules []config.Transformation) {
	for _, row := range batch.Rows {
		for _, rule := range rules {
			t.applyRule(row, rule)
		}
	}
}

func (t *Transformer) applyRule(row types.Row, rule config.Transformation) {
	val, exists := row[rule.Column]

	switch rule.Action {
	case "lowercase":
		if exists && val != nil {
			if strVal, ok := val.(string); ok {
				row[rule.Column] = strings.ToLower(strVal)
			}
		}
	case "uppercase":
		if exists && val != nil {
			if strVal, ok := val.(string); ok {
				row[rule.Column] = strings.ToUpper(strVal)
			}
		}
	case "drop":
		delete(row, rule.Column)
	case "default":
		// If nil or missing, set default value
		if val == nil {
			if defVal, ok := rule.Params["value"]; ok {
				row[rule.Column] = defVal
			}
		}
	}
}