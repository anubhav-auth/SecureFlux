package config

import (
	"os"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	// 1. Create a dummy config file
	content := []byte(`
source: "postgres://test"
dest: "mysql://test"
batch_size: 100
mappings:
  - table: "users"
    transformations:
      - column: "email"
        action: "lowercase"
type_overrides:
  - source_system: "postgres"
    target_system: "mysql"
    mappings:
      - source_type: "JSONB"
        target_type: "JSON"
`)
	tmpfile, err := os.CreateTemp("", "config_test_*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tmpfile.Name()) // clean up

	if _, err := tmpfile.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tmpfile.Close(); err != nil {
		t.Fatal(err)
	}

	// 2. Load Config
	cfg, err := LoadConfig(tmpfile.Name())
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}

	// 3. Assertions
	if cfg.BatchSize != 100 {
		t.Errorf("Expected BatchSize 100, got %d", cfg.BatchSize)
	}
	if len(cfg.Mappings) != 1 {
		t.Errorf("Expected 1 mapping, got %d", len(cfg.Mappings))
	}
	if cfg.Mappings[0].Table != "users" {
		t.Errorf("Expected table 'users', got '%s'", cfg.Mappings[0].Table)
	}
	
	// 4. Verify v2 Type Overrides
	if len(cfg.TypeOverrides) != 1 {
		t.Errorf("Expected 1 type override group, got %d", len(cfg.TypeOverrides))
	} else {
		override := cfg.TypeOverrides[0]
		if override.SourceSystem != "postgres" {
			t.Errorf("Expected source system postgres, got %s", override.SourceSystem)
		}
		if len(override.Mappings) != 1 {
			t.Errorf("Expected 1 mapping rule, got %d", len(override.Mappings))
		}
		if override.Mappings[0].SourceType != "JSONB" {
			t.Errorf("Expected source type JSONB, got %s", override.Mappings[0].SourceType)
		}
	}

	// 5. Test Environment Variable Override
	os.Setenv("SYNQ_SOURCE_DSN", "postgres://env_override")
	// Re-load to pick up env var
	cfgEnv, err := LoadConfig(tmpfile.Name())
	if err != nil {
		t.Fatal(err)
	}
	if cfgEnv.SourceDSN != "postgres://env_override" {
		t.Errorf("Env var override failed. Got: %s", cfgEnv.SourceDSN)
	}
}