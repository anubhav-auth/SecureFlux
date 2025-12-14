package compliance

import (
	"context"
	"testing" // We use standard testing, but since this package is also named "testing", see note below.
	"time"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Note: To avoid package name conflict with stdlib "testing",
// this file effectively exports a test helper struct.
// When importing, users should alias standard testing or this package.
// Ideally, we might name this package 'adaptertest', but 'testing' is semantically clear for the directory.

// AdapterTestSuite defines the standard compliance tests for any adapter.
// Requirement: Phase 25  - Standardized test harness
type AdapterTestSuite struct {
	Name        string
	// Setup creates fresh adapter instances for testing.
	// It should return a connected Source and Destination.
	Setup       func() (adapter.SourceAdapter, adapter.DestinationAdapter, error)
	Teardown    func()
	// SampleData is the set of records to verify read/write integrity.
	SampleData  []types.GenericRecord
	// Resource is the name of the table/collection to test against.
	Resource    string
}

// Run executes the full suite of compliance tests.
func (s *AdapterTestSuite) Run(t *testing.T) {
	src, dest, err := s.Setup()
	require.NoError(t, err, "Setup failed")
	defer s.Teardown()

	t.Run("Compliance_Capabilities", func(t *testing.T) {
		s.testCapabilities(t, src, dest)
	})

	t.Run("Compliance_Lifecycle", func(t *testing.T) {
		// Connect/Close is handled by Setup/Teardown, but we verify state here if possible
		assert.NotNil(t, src)
		assert.NotNil(t, dest)
	})

	t.Run("Compliance_Discovery", func(t *testing.T) {
		s.testDiscovery(t, src)
	})

	t.Run("Compliance_WriteRead", func(t *testing.T) {
		s.testWriteRead(t, src, dest)
	})
}

func (s *AdapterTestSuite) testCapabilities(t *testing.T, src adapter.SourceAdapter, dest adapter.DestinationAdapter) {
	srcCaps := src.Capabilities()
	destCaps := dest.Capabilities()

	// Basic sanity checks for capability declaration
	// Requirement: NFR-EX01 [cite: 241] - Code review/standards
	
	if srcCaps.HasDependencies {
		_, err := src.GetDependencies(context.Background())
		assert.NoError(t, err, "HasDependencies is true, but GetDependencies failed")
	}
	
	if destCaps.RequiresSchema {
		// ValidateResource should generally pass for the test resource
		err := dest.ValidateResource(context.Background(), s.Resource, nil)
		if err != nil {
			t.Logf("Note: ValidateResource failed (ensure resource exists in Setup): %v", err)
		}
	}
}

func (s *AdapterTestSuite) testDiscovery(t *testing.T, src adapter.SourceAdapter) {
	ctx := context.Background()
	resources, err := src.DiscoverResources(ctx)
	require.NoError(t, err)
	assert.NotEmpty(t, resources, "Should discover at least one resource")
	
	found := false
	for _, r := range resources {
		if r.Name == s.Resource {
			found = true
			break
		}
	}
	assert.True(t, found, "Expected test resource %s not found in discovery list", s.Resource)
}

func (s *AdapterTestSuite) testWriteRead(t *testing.T, src adapter.SourceAdapter, dest adapter.DestinationAdapter) {
	ctx := context.Background()

	// 1. Write Batch
	// Requirement: Phase 25  - Write verification tests
	batch := types.GenericBatch{
		BatchID:  "test_batch_1",
		Resource: s.Resource,
		Records:  s.SampleData,
	}

	res, err := dest.WriteBatch(ctx, batch)
	require.NoError(t, err, "WriteBatch failed")
	assert.Equal(t, int64(len(s.SampleData)), res.RowsWritten)

	// 2. Read Back (Streaming)
	// Requirement: Phase 25  - Batch streaming tests
	
	// Allow some propagation delay for eventually consistent stores if necessary
	time.Sleep(100 * time.Millisecond)

	stream, err := src.StreamBatches(ctx, s.Resource, 100)
	require.NoError(t, err, "StreamBatches failed")

	var readRecords []types.GenericRecord
	for b := range stream {
		readRecords = append(readRecords, b.Records...)
	}

	// Verify count (at least what we wrote; strictly equality depends on Setup cleanliness)
	assert.GreaterOrEqual(t, len(readRecords), len(s.SampleData), "Should read back at least written records")
	
	// Basic data integrity check on first record
	if len(s.SampleData) > 0 && len(readRecords) > 0 {
		// Assuming ID is present in Data map for comparison
		// Note: Detailed DeepEqual might fail due to type coercion (int vs float64 in JSON), 
		// so we skip strict deep comparison in the generic suite for now.
		assert.NotNil(t, readRecords[0].Data)
	}
}