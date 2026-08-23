package adapter_test

import (
	"testing"

	_ "github.com/anubhav-auth/synq/internal/adapter/mongodb"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	"github.com/anubhav-auth/synq/internal/adapter"
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
	"github.com/stretchr/testify/assert"
)

// Regression test for AUDIT.md issue #4: duplicate init() registrations made
// effective capabilities depend on import order. Each scheme must appear
// exactly once in the registry.
func TestNoDuplicateAdapterRegistrations(t *testing.T) {
	counts := make(map[string]int)
	for _, info := range adapter.ListAdapters() {
		for _, role := range info.Roles {
			counts[info.Scheme+"."+role]++
		}
	}
	for key, n := range counts {
		assert.Equal(t, 1, n, "registration %q appears %d times", key, n)
	}
}

// All four built-in adapters must be present exactly once, both roles.
func TestBuiltinAdaptersRegisteredOnce(t *testing.T) {
	want := []string{"postgres", "mysql", "sqlite", "mongodb"}
	infos := adapter.ListAdapters()
	got := make(map[string]adapter.AdapterInfo, len(infos))
	for _, info := range infos {
		got[info.Scheme] = info
	}
	for _, scheme := range want {
		info, ok := got[scheme]
		if assert.True(t, ok, "scheme %q not registered", scheme) {
			assert.Len(t, info.Roles, 2,
				"scheme %q must register exactly source and destination, got %v", scheme, info.Roles)
		}
	}
}

// AUDIT FIX #4: registry flags must match the adapters' own Capabilities().
// MySQL upsert was previously true in the registry but false on the adapter.
func TestRegistryFlagsMatchAdapters(t *testing.T) {
	// mysql destination: no ON DUPLICATE KEY implemented -> no upsert anywhere.
	var destCaps *adapter.DestinationCapabilities
	for _, info := range adapter.ListAdapters() {
		if info.Scheme == "mysql" {
			destCaps = info.DestCaps
		}
	}
	if assert.NotNil(t, destCaps, "mysql not registered") {
		assert.False(t, destCaps.SupportsUpsert,
			"mysql destination does not implement ON DUPLICATE KEY; registry must report false")
	}
}

// Postgres source must report parallel read support (pool-backed streams).
func TestPostgresParallelReadConsistent(t *testing.T) {
	var srcCaps *adapter.SourceCapabilities
	for _, info := range adapter.ListAdapters() {
		if info.Scheme == "postgres" {
			srcCaps = info.SourceCaps
		}
	}
	if assert.NotNil(t, srcCaps, "postgres not registered") {
		assert.True(t, srcCaps.SupportsParallelRead,
			"postgres pool-backed source supports parallel reads")
	}
}
