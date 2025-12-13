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
	
	if workers < 1 {
		workers = 1
	}

	return &Transformer{
		mappings: rules,
		workers:  workers,
	}
}

func (t *Transformer) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan *types.GenericBatch {
	out := make(chan *types.GenericBatch)
	var wg sync.WaitGroup

	for i := 0; i < t.workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for batch := range input {
				// Apply transformations if rules exist for this resource
				if rules, ok := t.mappings[batch.Resource]; ok {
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

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}

func (t *Transformer) applyTransformations(batch *types.GenericBatch, rules []config.Transformation) {
	for i := range batch.Records {
		// Pass pointer to modify in place
		t.applyRule(&batch.Records[i], rules)
	}
}

func (t *Transformer) applyRule(record *types.GenericRecord, rules []config.Transformation) {
	for _, rule := range rules {
		val, exists := record.Data[rule.Column]

		switch rule.Action {
		case "lowercase":
			if exists && val != nil {
				if strVal, ok := val.(string); ok {
					record.Data[rule.Column] = strings.ToLower(strVal)
				}
			}
		case "uppercase":
			if exists && val != nil {
				if strVal, ok := val.(string); ok {
					record.Data[rule.Column] = strings.ToUpper(strVal)
				}
			}
		case "drop":
			delete(record.Data, rule.Column)
		case "default":
			if val == nil {
				if defVal, ok := rule.Params["value"]; ok {
					record.Data[rule.Column] = defVal
				}
			}
		case "mask":
			if exists && val != nil {
				if strVal, ok := val.(string); ok {
					visible := 4
					if v, ok := rule.Params["visible_chars"]; ok {
						if i, ok := v.(int); ok {
							visible = i
						} else if f, ok := v.(float64); ok {
							visible = int(f)
						}
					}
					maskChar := "*"
					if v, ok := rule.Params["mask_char"]; ok {
						if s, ok := v.(string); ok {
							maskChar = s
						}
					}
					if len(strVal) > visible {
						maskedLen := len(strVal) - visible
						record.Data[rule.Column] = strings.Repeat(maskChar, maskedLen) + strVal[maskedLen:]
					}
				}
			}
		case "truncate":
			if exists && val != nil {
				if strVal, ok := val.(string); ok {
					limit := 0
					if v, ok := rule.Params["length"]; ok {
						if i, ok := v.(int); ok {
							limit = i
						} else if f, ok := v.(float64); ok {
							limit = int(f)
						}
					}
					if limit > 0 && len(strVal) > limit {
						record.Data[rule.Column] = strVal[:limit]
					}
				}
			}
		}
	}
}