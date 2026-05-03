// internal/types/state.go
package types

import "time"

type MigrationStatus string

const (
	StatusPending    MigrationStatus = "pending"
	StatusInProgress MigrationStatus = "in_progress"
	StatusCompleted  MigrationStatus = "completed"
	StatusFailed     MigrationStatus = "failed"
)

type ResourceState struct {
	ResourceName string          `json:"resource"`
	LastPK       interface{}     `json:"last_pk,omitempty"`
	LastCursor   string          `json:"last_cursor,omitempty"`
	Status       MigrationStatus `json:"status"`
	RowsSynced   int64           `json:"rows_synced"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type MigrationState struct {
	ID        string                   `json:"id"`
	Resources map[string]ResourceState `json:"resources"`
	UpdatedAt time.Time                `json:"updated_at"`
}
