package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxRecentRuns = 25

// History actor kinds attribute each run to who triggered it.
const (
	ActorHuman = "human"
	ActorAgent = "agent"
	ActorRPA   = "rpa"
	ActorCLI   = "cli"
	ActorBot   = "bot"
)

// RecentRun records one completed or failed desktop conversion or API call for
// the Home recent list and Queue & history screen.
type RecentRun struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Tool       string    `json:"tool"`
	ToolName   string    `json:"tool_name"`
	RouteSrc   string    `json:"route_src,omitempty"`
	RouteDst   string    `json:"route_dst,omitempty"`
	Detail     string    `json:"detail"`
	OutputDir  string    `json:"output_dir"`
	Success    bool      `json:"success"`
	At         time.Time `json:"at"`
	ActorKind  string    `json:"actor_kind,omitempty"`
	ActorLabel string    `json:"actor_label,omitempty"`
	SourceURL  string    `json:"source_url,omitempty"`
	DurationMS int64     `json:"duration_ms,omitempty"`
	BytesIn    int64     `json:"bytes_in,omitempty"`
	BytesOut   int64     `json:"bytes_out,omitempty"`
}

// historyTable is the desktop app's own: what a run was called and where its
// results went, which the conversions table does not record. It is created here
// rather than by a migration, so that the web-view app, which shares the
// database, never meets a migration it does not know.
const historyTable = `CREATE TABLE IF NOT EXISTS desktop_history (
	id          TEXT PRIMARY KEY,
	user_id     INTEGER NOT NULL,
	at          INTEGER NOT NULL,
	run         TEXT NOT NULL,
	actor_kind  TEXT NOT NULL DEFAULT 'human',
	actor_label TEXT NOT NULL DEFAULT 'Desktop',
	source_url  TEXT NOT NULL DEFAULT '',
	duration_ms INTEGER NOT NULL DEFAULT 0,
	bytes_in    INTEGER NOT NULL DEFAULT 0,
	bytes_out   INTEGER NOT NULL DEFAULT 0
)`

type historyColumnMigration struct {
	name string
	ddl  string
}

var historyExtraColumns = []historyColumnMigration{
	{name: "actor_kind", ddl: "ALTER TABLE desktop_history ADD COLUMN actor_kind TEXT NOT NULL DEFAULT 'human'"},
	{name: "actor_label", ddl: "ALTER TABLE desktop_history ADD COLUMN actor_label TEXT NOT NULL DEFAULT 'Desktop'"},
	{name: "source_url", ddl: "ALTER TABLE desktop_history ADD COLUMN source_url TEXT NOT NULL DEFAULT ''"},
	{name: "duration_ms", ddl: "ALTER TABLE desktop_history ADD COLUMN duration_ms INTEGER NOT NULL DEFAULT 0"},
	{name: "bytes_in", ddl: "ALTER TABLE desktop_history ADD COLUMN bytes_in INTEGER NOT NULL DEFAULT 0"},
	{name: "bytes_out", ddl: "ALTER TABLE desktop_history ADD COLUMN bytes_out INTEGER NOT NULL DEFAULT 0"},
}

const historyTimeout = 5 * time.Second

// IsSafeHTTPURL reports whether raw is a strictly valid http:// or https:// URL
// safe to expose as a clickable external link. Any other scheme (javascript:,
// file://, data:, etc.) or malformed URL is rejected.
func IsSafeHTTPURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, "\r\n\x00") {
		return false
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}

	return strings.TrimSpace(u.Host) != ""
}

// normalizeActor normalizes an actor kind and label, falling back to Desktop
// human attribution when empty.
func normalizeActor(kind, label string) (string, string) {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case ActorHuman, ActorAgent, ActorRPA, ActorCLI, ActorBot:
	default:
		k = ActorHuman
	}

	lbl := strings.TrimSpace(label)
	if lbl == "" {
		switch k {
		case ActorAgent:
			lbl = "Agent"
		case ActorRPA:
			lbl = "RPA"
		case ActorCLI:
			lbl = "CLI"
		case ActorBot:
			lbl = "Bot"
		default:
			lbl = "Desktop"
		}
	}

	return k, lbl
}

// migrateHistoryTable idempotently adds Plan 020 rich-history columns to an
// existing desktop_history SQLite table.
func (b *Backend) migrateHistoryTable(ctx context.Context) error {
	rows, err := b.accounts.DB.QueryContext(ctx, "PRAGMA table_info(desktop_history)")
	if err != nil {
		return fmt.Errorf("desktopui: inspect history columns: %w", err)
	}

	existing := make(map[string]bool)
	for rows.Next() {
		var (
			cid     int
			name    string
			colType string
			notNull int
			dflt    any
			pk      int
		)
		if scanErr := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); scanErr != nil {
			_ = rows.Close()
			return fmt.Errorf("desktopui: scan history column info: %w", scanErr)
		}
		existing[strings.ToLower(strings.TrimSpace(name))] = true
	}

	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("desktopui: iterate history column info: %w", err)
	}
	_ = rows.Close()

	for _, col := range historyExtraColumns {
		if existing[col.name] {
			continue
		}
		if _, err := b.accounts.DB.ExecContext(ctx, col.ddl); err != nil {
			return fmt.Errorf("desktopui: add history column %s: %w", col.name, err)
		}
	}

	return nil
}

func (b *Backend) signedIn() int64 {
	b.mu.RLock()
	defer b.mu.RUnlock()

	return b.user
}

// signedInID is the account's id as the pipeline records it, "" for none.
func (b *Backend) signedInID() string {
	if id := b.signedIn(); id != 0 {
		return strconv.FormatInt(id, 10)
	}

	return ""
}

// RecentRuns returns the account's latest runs, newest first.
func (b *Backend) RecentRuns() []RecentRun {
	user := b.signedIn()
	if user == 0 {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()

	runs, err := b.readRuns(ctx, user)
	if err != nil {
		slog.WarnContext(ctx, "desktopui: could not read the history", "err", err)
	}

	return runs
}

func (b *Backend) readRuns(ctx context.Context, user int64) ([]RecentRun, error) {
	rows, err := b.accounts.DB.QueryContext(ctx,
		"SELECT run, actor_kind, actor_label, source_url, duration_ms, bytes_in, bytes_out "+
			"FROM desktop_history WHERE user_id = "+b.placeholder(1)+" ORDER BY at DESC LIMIT "+
			strconv.Itoa(maxRecentRuns), user)
	if err != nil {
		return nil, fmt.Errorf("desktopui: list the history: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var runs []RecentRun

	for rows.Next() {
		var (
			raw        string
			actorKind  string
			actorLabel string
			sourceURL  string
			durationMS int64
			bytesIn    int64
			bytesOut   int64
		)
		if err := rows.Scan(
			&raw,
			&actorKind,
			&actorLabel,
			&sourceURL,
			&durationMS,
			&bytesIn,
			&bytesOut,
		); err != nil {
			return runs, fmt.Errorf("desktopui: read the history: %w", err)
		}

		var run RecentRun
		if err := json.Unmarshal([]byte(raw), &run); err != nil {
			return runs, fmt.Errorf("desktopui: decode a history row: %w", err)
		}

		if run.ActorKind == "" {
			run.ActorKind = actorKind
		}
		if run.ActorLabel == "" {
			run.ActorLabel = actorLabel
		}
		run.ActorKind, run.ActorLabel = normalizeActor(run.ActorKind, run.ActorLabel)

		if run.SourceURL == "" {
			run.SourceURL = sourceURL
		}
		if run.DurationMS == 0 && durationMS > 0 {
			run.DurationMS = durationMS
		}
		if run.BytesIn == 0 && bytesIn > 0 {
			run.BytesIn = bytesIn
		}
		if run.BytesOut == 0 && bytesOut > 0 {
			run.BytesOut = bytesOut
		}

		runs = append(runs, run)
	}

	return runs, rows.Err()
}

// RecordRun adds a run to the account's history and returns the latest runs.
func (b *Backend) RecordRun(run RecentRun) ([]RecentRun, error) {
	user := b.signedIn()
	if user == 0 {
		return nil, ErrSignedOut
	}

	if run.At.IsZero() {
		run.At = b.now()
	}

	if run.ActorKind == "" && run.ActorLabel == "" {
		run.ActorKind, run.ActorLabel = b.DefaultActor()
	}
	run.ActorKind, run.ActorLabel = normalizeActor(run.ActorKind, run.ActorLabel)
	run.SourceURL = strings.TrimSpace(run.SourceURL)
	if run.DurationMS < 0 {
		run.DurationMS = 0
	}
	if run.BytesIn < 0 {
		run.BytesIn = 0
	}
	if run.BytesOut < 0 {
		run.BytesOut = 0
	}

	raw, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("desktopui: encode a history row: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()

	if _, err := b.accounts.DB.ExecContext(ctx,
		"INSERT INTO desktop_history "+
			"(id, user_id, at, run, actor_kind, actor_label, source_url, duration_ms, bytes_in, bytes_out) "+
			"VALUES ("+
			b.placeholder(1)+", "+b.placeholder(2)+", "+b.placeholder(3)+", "+b.placeholder(4)+", "+
			b.placeholder(5)+", "+b.placeholder(6)+", "+b.placeholder(7)+", "+b.placeholder(8)+", "+
			b.placeholder(9)+", "+b.placeholder(10)+")",
		run.ID, user, run.At.UnixNano(), string(raw),
		run.ActorKind, run.ActorLabel, run.SourceURL, run.DurationMS, run.BytesIn, run.BytesOut,
	); err != nil {
		return nil, fmt.Errorf("desktopui: record the run: %w", err)
	}

	return b.readRuns(ctx, user)
}

// ClearRecentRuns deletes the account's history.
func (b *Backend) ClearRecentRuns() error {
	user := b.signedIn()
	if user == 0 {
		return ErrSignedOut
	}

	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()

	if _, err := b.accounts.DB.ExecContext(ctx,
		"DELETE FROM desktop_history WHERE user_id = "+b.placeholder(1), user); err != nil {
		return fmt.Errorf("desktopui: clear the history: %w", err)
	}

	return nil
}
