package pipeline

import (
	"context"
	"strings"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
)

type Transformer struct {
	mappings map[string][]config.Transformation // Map table name to rules for O(1) lookup
}

func NewTransformer(mappings []config.TableMapping) *Transformer {
	// optimize lookup: convert slice to map
	rules := make(map[string][]config.Transformation)
	for _, m := range mappings {
		rules[m.Table] = m.Transformations
	}
	return &Transformer{
		mappings: rules,
	}
}

func (t *Transformer) Start(ctx context.Context, input <-chan *types.Batch) <-chan *types.Batch {
	out := make(chan *types.Batch)

	go func() {
		defer close(out)

		for batch := range input {
			// Pass through error batches immediately
			if batch.Error != nil {
				out <- batch
				continue
			}

			// Apply transformations if rules exist for this table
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