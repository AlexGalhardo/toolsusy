// Package apiclientstore persists local-first API Client collections, saved
// requests, environments (with secret variables encrypted at rest), and
// scrubbed execution history across SQLite and PostgreSQL.
package apiclientstore

import (
	"encoding/json"
	"time"
)

// Collection groups saved API requests for a single user.
type Collection struct {
	ID          string    `db:"id"          json:"id"`
	UserID      string    `db:"user_id"     json:"-"`
	Name        string    `db:"name"        json:"name"`
	Description string    `db:"description" json:"description"`
	SortOrder   int       `db:"sort_order"  json:"sort_order"`
	CreatedAt   time.Time `db:"created_at"  json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"  json:"updated_at"`
}

// Table implements orm.Tabler.
func (Collection) Table() string { return "api_collections" }

// PrimaryKey implements orm.Keyer.
func (Collection) PrimaryKey() string { return "id" }

// SavedRequest is a stored API request inside a collection.
type SavedRequest struct {
	ID           string          `db:"id"            json:"id"`
	UserID       string          `db:"user_id"       json:"-"`
	CollectionID string          `db:"collection_id" json:"collection_id"`
	FolderPath   string          `db:"folder_path"   json:"folder_path"`
	Name         string          `db:"name"          json:"name"`
	Protocol     string          `db:"protocol"      json:"protocol"`
	Method       string          `db:"method"        json:"method"`
	URL          string          `db:"url"           json:"url"`
	ConfigJSON   string          `db:"config_json"   json:"-"`
	Config       json.RawMessage `db:"-"             json:"config"`
	SortOrder    int             `db:"sort_order"    json:"sort_order"`
	CreatedAt    time.Time       `db:"created_at"    json:"created_at"`
	UpdatedAt    time.Time       `db:"updated_at"    json:"updated_at"`
}

// Table implements orm.Tabler.
func (SavedRequest) Table() string { return "api_requests" }

// PrimaryKey implements orm.Keyer.
func (SavedRequest) PrimaryKey() string { return "id" }

// EnvVar is a single variable inside an Environment. When Secret is true,
// Value is sealed via crypt.Encrypter before touching the database.
type EnvVar struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	Secret    bool   `json:"secret"`
	Enabled   bool   `json:"enabled"`
	SealedVal string `json:"sealed_value,omitempty"`
}

// Environment holds reusable {{variable}} values for a user.
type Environment struct {
	ID        string    `db:"id"         json:"id"`
	UserID    string    `db:"user_id"    json:"-"`
	Name      string    `db:"name"       json:"name"`
	IsActive  bool      `db:"is_active"  json:"is_active"`
	VarsJSON  string    `db:"vars_json"  json:"-"`
	Vars      []EnvVar  `db:"-"          json:"vars"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
	UpdatedAt time.Time `db:"updated_at" json:"updated_at"`
}

// Table implements orm.Tabler.
func (Environment) Table() string { return "api_environments" }

// PrimaryKey implements orm.Keyer.
func (Environment) PrimaryKey() string { return "id" }

// HistoryEntry records one executed API request with secrets scrubbed.
type HistoryEntry struct {
	ID                  string          `db:"id"                    json:"id"`
	UserID              string          `db:"user_id"               json:"-"`
	Protocol            string          `db:"protocol"              json:"protocol"`
	Method              string          `db:"method"                json:"method"`
	URL                 string          `db:"url"                   json:"url"`
	ActorKind           string          `db:"actor_kind"            json:"actor_kind"`
	ActorLabel          string          `db:"actor_label"           json:"actor_label"`
	StatusCode          int             `db:"status_code"           json:"status_code"`
	DurationMS          int64           `db:"duration_ms"           json:"duration_ms"`
	BytesOut            int64           `db:"bytes_out"             json:"bytes_out"`
	RequestSnapshotJSON string          `db:"request_snapshot_json" json:"-"`
	RequestSnapshot     json.RawMessage `db:"-"                     json:"request_snapshot"`
	CreatedAt           time.Time       `db:"created_at"            json:"created_at"`
}

// Table implements orm.Tabler.
func (HistoryEntry) Table() string { return "api_history" }

// PrimaryKey implements orm.Keyer.
func (HistoryEntry) PrimaryKey() string { return "id" }
