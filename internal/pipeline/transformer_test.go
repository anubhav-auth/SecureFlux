package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
)

func TestTransformerActions(t *testing.T) {
	tests := []struct {
		name      string
		action    string
		params    map[string]interface{}
		inputVal  interface{}
		expectVal interface{}
		colName   string
		exists    bool
	}{
		{
			name:      "Lowercase string",
			action:    "lowercase",
			inputVal:  "HeLlO",
			expectVal: "hello",
			colName:   "email",
			exists:    true,
		},
		{
			name:      "Uppercase string",
			action:    "uppercase",
			inputVal:  "hello",
			expectVal: "HELLO",
			colName:   "status",
			exists:    true,
		},
		{
			name:      "Drop column",
			action:    "drop",
			inputVal:  "secret",
			expectVal: nil,
			colName:   "secret_key",
			exists:    false,
		},
		{
			name:      "Default value when nil",
			action:    "default",
			params:    map[string]interface{}{"value": "active"},
			inputVal:  nil,
			expectVal: "active",
			colName:   "status",
			exists:    true,
		},
		{
			name:      "Default value when missing",
			action:    "default",
			params:    map[string]interface{}{"value": "active"},
			inputVal:  nil, // but won't be set initially
			expectVal: "active",
			colName:   "missing_col",
			exists:    true,
		},
		{
			name:      "Mask string standard",
			action:    "mask",
			params:    map[string]interface{}{"visible_chars": 4, "mask_char": "*"},
			inputVal:  "1234567890",
			expectVal: "******7890",
			colName:   "ssn",
			exists:    true,
		},
		{
			name:      "Mask string short",
			action:    "mask",
			params:    map[string]interface{}{"visible_chars": 4, "mask_char": "*"},
			inputVal:  "123",
			expectVal: "123", // Too short to mask
			colName:   "ssn",
			exists:    true,
		},
		{
			name:      "Truncate string",
			action:    "truncate",
			params:    map[string]interface{}{"length": 5},
			inputVal:  "1234567890",
			expectVal: "12345",
			colName:   "desc",
			exists:    true,
		},
		{
			name:      "Truncate short string",
			action:    "truncate",
			params:    map[string]interface{}{"length": 10},
			inputVal:  "12345",
			expectVal: "12345", // Doesn't truncate
			colName:   "desc",
			exists:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mappings := []config.TableMapping{
				{
					Table: "users",
					Transformations: []config.Transformation{
						{
							Column: tc.colName,
							Action: tc.action,
							Params: tc.params,
						},
					},
				},
			}
			transformer := NewTransformer(mappings, 1)

			data := make(map[string]interface{})
			if tc.name != "Default value when missing" {
				data[tc.colName] = tc.inputVal
			}

			batch := types.GetBatch()
			batch.Resource = "users"
			batch.Records = []types.GenericRecord{
				{Data: data},
			}

			inputCh := make(chan *types.GenericBatch, 1)
			inputCh <- batch
			close(inputCh)

			outCh := transformer.Start(context.Background(), inputCh)
			
			select {
			case outBatch := <-outCh:
				assert.Len(t, outBatch.Records, 1)
				val, exists := outBatch.Records[0].Data[tc.colName]
				assert.Equal(t, tc.exists, exists)
				if tc.exists {
					assert.Equal(t, tc.expectVal, val)
				}
			case <-time.After(1 * time.Second):
				t.Fatal("Timeout waiting for transformer")
			}
		})
	}
}
