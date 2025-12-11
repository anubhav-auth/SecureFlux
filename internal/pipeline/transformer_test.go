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

	transformer := NewTransformer(mappings, 1)

	// 2. Setup Test Data using GenericRecord
	// Row 1: Needs all transformations
	rec1 := types.GenericRecord{
		ID:       "1",
		Resource: "users",
		Data: map[string]interface{}{
			"email":  "Test@Example.com",
			"code":   "abc",
			"secret": "hidden_value",
			"role":   nil, // Should be replaced by default
			"age":    25,  // Should be untouched
		},
	}

	// Row 2: Should NOT accept default for 'role'
	rec2 := types.GenericRecord{
		ID:       "2",
		Resource: "users",
		Data: map[string]interface{}{
			"email": "A@b.com",
			"role":  "admin",
		},
	}

	batch := &types.GenericBatch{
		Resource: "users",
		Records:  []types.GenericRecord{rec1, rec2},
	}

	// 3. Run Pipeline
	inCh := make(chan *types.GenericBatch, 1)
	inCh <- batch
	close(inCh)

	outCh := transformer.Start(context.Background(), inCh)
	resultBatch := <-outCh

	// 4. Verify Results
	if len(resultBatch.Records) != 2 {
		t.Fatalf("Expected 2 records, got %d", len(resultBatch.Records))
	}

	r1Data := resultBatch.Records[0].Data
	
	// Check Lowercase
	if r1Data["email"] != "test@example.com" {
		t.Errorf("Lowercase failed. Got: %v", r1Data["email"])
	}
	// Check Uppercase
	if r1Data["code"] != "ABC" {
		t.Errorf("Uppercase failed. Got: %v", r1Data["code"])
	}
	// Check Drop
	if _, exists := r1Data["secret"]; exists {
		t.Errorf("Drop failed. Key 'secret' still exists.")
	}
	// Check Default
	if r1Data["role"] != "guest" {
		t.Errorf("Default failed. Got: %v, Want: guest", r1Data["role"])
	}
	// Check Untouched
	if r1Data["age"] != 25 {
		t.Errorf("Untouched column changed. Got: %v", r1Data["age"])
	}

	r2Data := resultBatch.Records[1].Data
	// Check Default logic (should not overwrite existing)
	if r2Data["role"] != "admin" {
		t.Errorf("Default overwrote existing value. Got: %v", r2Data["role"])
	}
}