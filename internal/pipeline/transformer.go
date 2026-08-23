package pipeline

import (
	"context"
	"strings"
	"sync"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
)

type transformTask struct {
	batch      *types.GenericBatch
	resultChan chan<- *types.GenericBatch
	wg         *sync.WaitGroup
}

type Transformer struct {
	mappings map[string][]config.Transformation
	workers  int
	taskChan chan transformTask
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

func NewTransformer(mappings []config.TableMapping, workers int) *Transformer {
	rules := make(map[string][]config.Transformation)
	for _, m := range mappings {
		rules[m.Table] = m.Transformations
	}
	
	if workers < 1 {
		workers = 1
	}

	ctx, cancel := context.WithCancel(context.Background())
	t := &Transformer{
		mappings: rules,
		workers:  workers,
		taskChan: make(chan transformTask, workers*10), // Larger buffer
		ctx:      ctx,
		cancel:   cancel,
	}

	// Start workers immediately
	for i := 0; i < workers; i++ {
		t.wg.Add(1)
		go t.worker()
	}

	return t
}

// Stop shuts down the global worker pool and waits for workers to finish
func (t *Transformer) Stop() {
	t.cancel()
	close(t.taskChan)
	t.wg.Wait()
}

func (t *Transformer) Start(ctx context.Context, input <-chan *types.GenericBatch) <-chan *types.GenericBatch {
	// FIX #6: Buffer the output channel to decouple transformer throughput from loader consumption.
	// Without this, transform workers block on send until the loader reads, wasting parallelism.
	bufSize := t.workers * 2
	if bufSize < 4 {
		bufSize = 4
	}
	out := make(chan *types.GenericBatch, bufSize)
	var resourceWg sync.WaitGroup

	go func() {
		defer func() {
			resourceWg.Wait() // Wait for all tasks of this resource to finish
			close(out)
		}()

			for {
				select {
				case batch, ok := <-input:
					if !ok {
						return
					}
					resourceWg.Add(1)
					select {
					case t.taskChan <- transformTask{batch: batch, resultChan: out, wg: &resourceWg}:
					case <-ctx.Done():
						resourceWg.Done()
						// AUDIT FIX #6: recycle the batch we were holding.
						types.PutBatch(batch)
						return
					case <-t.ctx.Done():
						resourceWg.Done()
						types.PutBatch(batch)
						return
					}
				case <-ctx.Done():
					return
				case <-t.ctx.Done():
					return
				}
			}
	}()

	return out
}

func (t *Transformer) worker() {
	defer t.wg.Done()
	for {
		select {
		case task, ok := <-t.taskChan:
			if !ok {
				return
			}
			// Apply transformations if rules exist for this resource
			if rules, ok := t.mappings[task.batch.Resource]; ok {
				t.applyTransformations(task.batch, rules)
			}

			select {
			case task.resultChan <- task.batch:
			case <-t.ctx.Done():
				// AUDIT FIX #6: consumer is gone; recycle instead of leaking
				// the pooled batch backing arrays.
				types.PutBatch(task.batch)
			}
			task.wg.Done()
		case <-t.ctx.Done():
			return
		}
	}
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