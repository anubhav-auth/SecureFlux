package pipeline

import (
	"context"
	"testing"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
)

func TestTransformer_Integration(t *testing.T) {
	// 1. Setup Configuration
	mappings := []config.TableMapping{
		{
			Table: "users",
			Transformations: []config.Transformation{
				{Column: "email", Action: "lowercase"},
				{Column: "code", Action: "uppercase"},
				{Column: "secret", Action: "drop"},
				{Column: "role", Action: "default", Params: map[string]interface{}{"value": "guest"}},
			},
		},
	}

	// FIX APPLIED: Added worker count "1" to match new signature
	transformer := NewTransformer(mappings, 1)

	// 2. Setup Test Data
	// Row 1: Needs all transformations
	row1 := types.Row{
		"email":  "Test@Example.com",
		"code":   "abc",
		"secret": "hidden_value",
		"role":   nil, // Should be replaced by default
		"age":    25,  // Should be untouched
	}

	// Row 2: Should NOT accept default for 'role'
	row2 := types.Row{
		"email": "A@b.com",
		"role":  "admin",
	}

	batch := &types.Batch{
		TableName: "users",
		Rows:      []types.Row{row1, row2},
	}

	// 3. Run Pipeline
	inCh := make(chan *types.Batch, 1)
	inCh <- batch
	close(inCh)

	outCh := transformer.Start(context.Background(), inCh)
	resultBatch := <-outCh

	// 4. Verify Results
	if len(resultBatch.Rows) != 2 {
		t.Fatalf("Expected 2 rows, got %d", len(resultBatch.Rows))
	}

	r1 := resultBatch.Rows[0]
	
	// Check Lowercase
	if r1["email"] != "test@example.com" {
		t.Errorf("Lowercase failed. Got: %v", r1["email"])
	}
	// Check Uppercase
	if r1["code"] != "ABC" {
		t.Errorf("Uppercase failed. Got: %v", r1["code"])
	}
	// Check Drop
	if _, exists := r1["secret"]; exists {
		t.Errorf("Drop failed. Key 'secret' still exists.")
	}
	// Check Default
	if r1["role"] != "guest" {
		t.Errorf("Default failed. Got: %v, Want: guest", r1["role"])
	}
	// Check Untouched
	if r1["age"] != 25 {
		t.Errorf("Untouched column changed. Got: %v", r1["age"])
	}

	r2 := resultBatch.Rows[1]
	// Check Default logic (should not overwrite existing)
	if r2["role"] != "admin" {
		t.Errorf("Default overwrote existing value. Got: %v", r2["role"])
	}
}