# Synq Adapter Development Guide

This guide describes how to build, test, and register a new database adapter for Synq v2.

## 1. Concepts

An **Adapter** allows Synq to talk to a specific data system.
- **SourceAdapter**: Reads data (extract) from a system.
- **DestinationAdapter**: Writes data (load) to a system.

Adapters are registered via a **Scheme** (e.g., `redis://`, `kafka://`, `snowflake://`). When a user provides a DSN with that scheme, Synq automatically uses your adapter.

## 2. Quick Start

Use the CLI scaffolding tool to generate the boilerplate code:

```bash
# Generate a new adapter named "redis"
synq adapter init redis
```

This creates a `redis-adapter/` directory with stub implementations for both source and destination.

3\. Implementing SourceAdapter
------------------------------

You must implement the `SourceAdapter` interface defined in `internal/adapter/source.go`.



```
type SourceAdapter interface {
    Connect(ctx context.Context, config AdapterConfig) error
    Close() error
    DiscoverResources(ctx context.Context) ([]Resource, error)
    GetResourceSchema(ctx context.Context, resource string) (*Schema, error)
    GetDependencies(ctx context.Context) ([]Dependency, error)
    StreamBatches(ctx context.Context, resource string, batchSize int) (<-chan *types.GenericBatch, error)    Capabilities() SourceCapabilities
}

```

### Key Responsibilities

1.  **Discovery**: `DiscoverResources` should list all tables, collections, or topics available to migrate.

2.  **Streaming**: `StreamBatches` is the core method. You must:

    -   Iterate over the source data.

    -   Convert data into `types.GenericRecord`.

    -   Group records into `types.GenericBatch` (respecting `batchSize`).

    -   Send batches to the returned channel.

3.  **Capabilities**: Accurately declare what your source supports (e.g., `HasSchema`, `HasDependencies`). This dictates which strategies the Orchestrator will choose.

4\. Implementing DestinationAdapter
-----------------------------------

You must implement the `DestinationAdapter` interface defined in `internal/adapter/destination.go`.

```
type DestinationAdapter interface {
    Connect(ctx context.Context, config AdapterConfig) error
    Close() error
    ValidateResource(ctx context.Context, resource string, schema *types.Schema) error
    PrepareResource(ctx context.Context, resource string, schema *types.Schema) error
    WriteBatch(ctx context.Context, batch GenericBatch) (*WriteResult, error)
    Commit(ctx context.Context) error
    Capabilities() DestinationCapabilities
}

```

### Key Responsibilities

1.  **WriteBatch**: Bulk insert the `GenericBatch.Records` into the target.

    -   If `SupportsTransactions` is true, you must handle rollback on error.

    -   If `SupportsTransactions` is false (e.g., many NoSQL stores), simply write and return the count of failed rows if partial failure occurs.

2.  **Validation**: `ValidateResource` should ensure the target table/collection exists or is accessible before migration starts.

5\. Testing
-----------

Synq provides a standardized compliance test suite to certify your adapter. You should create a `adapter_test.go` file in your package.

```
package myadapter

import (
    "testing"
    "[github.com/anubhav-auth/synq/internal/adapter/testing](https://github.com/anubhav-auth/synq/internal/adapter/testing)" // Import as adaptertest if needed
    "[github.com/anubhav-auth/synq/internal/types](https://github.com/anubhav-auth/synq/internal/types)"
)

func TestMyAdapter(t *testing.T) {
    suite := &testing.AdapterTestSuite{
        Name: "MyAdapter",
        // Setup returns connected Source and Destination instances
        Setup: func() (adapter.SourceAdapter, adapter.DestinationAdapter, error) {
            // Spin up Docker container or mock
            src, _ := NewMySource(...)
            dest, _ := NewMyDest(...)
            return src, dest, nil
        },
        Teardown: func() {
            // Cleanup
        },
        Resource: "test_table",
        SampleData: []types.GenericRecord{
            {ID: "1", Data: map[string]interface{}{"key": "value"}},
        },
    }

    // Runs standard compliance tests (Lifecycle, Capabilities, Read/Write)
    suite.Run(t)
}

```

6\. Registration
----------------

To make your adapter available to the CLI, register it in `internal/adapter/registry.go` (or in your package's `init()` function if importing as a plugin).

```
func init() {
    adapter.RegisterSource("myscheme", "My Adapter", mySourceCaps, NewMySource)
    adapter.RegisterDestination("myscheme", "My Adapter", myDestCaps, NewMyDest)
}
```