package desktopui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"time"
)

const maxRecentRuns = 25

// RecentRun records one completed or failed desktop conversion for the Home
// recent list and Queue & history screen.
type RecentRun struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Tool      string    `json:"tool"`
	ToolName  string    `json:"tool_name"`
	RouteSrc  string    `json:"route_src,omitempty"`
	RouteDst  string    `json:"route_dst,omitempty"`
	Detail    string    `json:"detail"`
	OutputDir string    `json:"output_dir"`
	Success   bool      `json:"success"`
	At        time.Time `json:"at"`
}

// historyTable is the desktop app's own: what a run was called and where its
// results went, which the conversions table does not record. It is created here
// rather than by a migration, so that the web-view app, which shares the
// database, never meets a migration it does not know.
const historyTable = `CREATE TABLE IF NOT EXISTS desktop_history (
	id      TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL,
	at      INTEGER NOT NULL,
	run     TEXT NOT NULL
)`

const historyTimeout = 5 * time.Second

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
		"SELECT run FROM desktop_history WHERE user_id = "+b.placeholder(1)+" ORDER BY at DESC LIMIT "+
			strconv.Itoa(maxRecentRuns), user)
	if err != nil {
		return nil, fmt.Errorf("desktopui: list the history: %w", err)
	}

	defer func() { _ = rows.Close() }()

	var runs []RecentRun

	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return runs, fmt.Errorf("desktopui: read the history: %w", err)
		}

		var run RecentRun
		if err := json.Unmarshal([]byte(raw), &run); err != nil {
			return runs, fmt.Errorf("desktopui: decode a history row: %w", err)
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

	raw, err := json.Marshal(run)
	if err != nil {
		return nil, fmt.Errorf("desktopui: encode a history row: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), historyTimeout)
	defer cancel()

	if _, err := b.accounts.DB.ExecContext(ctx,
		"INSERT INTO desktop_history (id, user_id, at, run) VALUES ("+
			b.placeholder(1)+", "+b.placeholder(2)+", "+b.placeholder(3)+", "+b.placeholder(4)+")",
		run.ID, user, run.At.UnixNano(), string(raw),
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
