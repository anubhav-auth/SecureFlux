package integration

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/anubhav-auth/synq/internal/config"
	"github.com/anubhav-auth/synq/internal/orchestrator"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"

	// Register Synq Adapters
	_ "github.com/anubhav-auth/synq/internal/adapter/postgres"
	_ "github.com/anubhav-auth/synq/internal/adapter/mysql"
	_ "github.com/anubhav-auth/synq/internal/adapter/sqlite"
)

func TestFullMeshMigration(t *testing.T) {
	testDataDir := "./test_data"
	_ = os.MkdirAll(testDataDir, 0755)

	envs := map[string]string{
		"postgres": "postgres://user:password@localhost:5432/source_db?sslmode=disable",
		// Fixed: Added parseTime=true to ensure dates are returned as time.Time objects
		"mysql":    "mysql://user:password@tcp(localhost:3306)/dest_db?parseTime=true",
		"sqlite":   fmt.Sprintf("sqlite://%s/integration.db", testDataDir), 
	}

	for srcName, srcDSN := range envs {
		for destName, destDSN := range envs {
			if srcName == destName { continue }

			testName := fmt.Sprintf("%s_to_%s", srcName, destName)
			t.Run(testName, func(t *testing.T) {
				runTypeCheck(t, srcName, srcDSN, destName, destDSN, testDataDir)
			})
		}
	}
}

func runTypeCheck(t *testing.T, srcType, srcDSN, destType, destDSN, dataDir string) {
	ctx := context.Background()
	
	t.Logf("Seeding Source: %s", srcType)
	srcSeeder := NewSeeder(srcDSN)
	srcSeeder.SetupDB(t, true)

	t.Logf("Preparing Destination: %s", destType)
	destSeeder := NewSeeder(destDSN)
	destSeeder.SetupDB(t, false) 

	dlqPath := filepath.Join(dataDir, fmt.Sprintf("failures_%s_%s.jsonl", srcType, destType))
	reportPath := filepath.Join(dataDir, fmt.Sprintf("report_%s_%s.json", srcType, destType))
	os.Remove(dlqPath)
	os.Remove(reportPath)

	cfg := &config.Config{
		SourceDSN:      srcDSN,
		DestDSN:        destDSN,
		BatchSize:      100,
		Workers:        1,
		ErrorThreshold: 0.0,
		DLQPath:        dlqPath,
		OutputPath:     reportPath,
		AllowInsecure:  true,
		Strategies: config.StrategiesConfig{
			Dependency:  "topological", 
			TypeMapping: "auto",
		},
		Tables: config.TableFilter{
			Include: []string{"all_types"},
		},
	}

	err := orchestrator.Run(ctx, cfg)
	require.NoError(t, err)

	verifyRow1(t, destType, destDSN)
}

func verifyRow1(t *testing.T, scheme, dsn string) {
	driver := scheme
	cleanDSN := dsn
	if scheme != "postgres" {
		cleanDSN = strings.Replace(dsn, scheme+"://", "", 1)
	} else {
		driver = "pgx"
	}
	
	db, err := sql.Open(driver, cleanDSN)
	require.NoError(t, err)
	defer db.Close()

	var (
		vChar, vText, vInt, vBigInt, vFloat, vBool, vDate, vDateTime, vBlob, vJson interface{}
	)

	query := `SELECT col_varchar, col_text, col_int, col_bigint, col_float, col_bool, col_date, col_datetime, col_blob, col_json FROM all_types WHERE id = 1`
	err = db.QueryRow(query).Scan(&vChar, &vText, &vInt, &vBigInt, &vFloat, &vBool, &vDate, &vDateTime, &vBlob, &vJson)
	require.NoError(t, err, "Failed to fetch row 1")

	assert.Equal(t, "Special: ✨🔥🚀", toString(vChar))
	assert.Equal(t, 1000, len(toString(vText)))
	
	// Float precision check
	assert.InDelta(t, 12345.67891, toFloat64(vFloat), 0.00001)

	// Time check
	ts := toTime(vDateTime)
	assert.Equal(t, 2023, ts.Year(), "Year mismatch")
	assert.Equal(t, time.Month(12), ts.Month(), "Month mismatch")

	// Blob check
	assert.Equal(t, []byte{0xDE, 0xAD, 0xBE, 0xEF}, toBytes(vBlob))
	
	// JSON check
	jsonStr := toString(vJson)
	assert.Contains(t, jsonStr, "value")
}

// Helpers
func toString(v interface{}) string {
	if v == nil { return "" }
	switch val := v.(type) {
	case []byte: return string(val)
	case string: return val
	default: return fmt.Sprintf("%v", val)
	}
}

func toFloat64(v interface{}) float64 {
	if v == nil { return 0 }
	switch val := v.(type) {
	case float64: return val
	case []byte: f, _ := strconv.ParseFloat(string(val), 64); return f
	case string: f, _ := strconv.ParseFloat(val, 64); return f
	default: return 0
	}
}

func toBytes(v interface{}) []byte {
	if v == nil { return nil }
	switch val := v.(type) {
	case []byte: return val
	case string: return []byte(val)
	default: return nil
	}
}

func toTime(v interface{}) time.Time {
	if v == nil { return time.Time{} }
	switch val := v.(type) {
	case time.Time: return val
	case string:
		// Attempt parsing common SQL formats including MySQL default
		formats := []string{
			time.RFC3339,
			"2006-01-02 15:04:05.999999",
			"2006-01-02 15:04:05",
		}
		for _, f := range formats {
			if t, err := time.Parse(f, val); err == nil { return t }
		}
	}
	return time.Time{}
}