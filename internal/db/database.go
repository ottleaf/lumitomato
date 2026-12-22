package db

import (
	"database/sql"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const (
	SyncStatusSynced  = 0
	SyncStatusPending = 1

	TimeLayout = "2006-01-02 15:04:05"
)

// TimelineLog matches the tomato-clock-3.0 SQLite schema.
type TimelineLog struct {
	ID         int64  `json:"id"`
	Content    string `json:"content"`
	TimeSpan   int    `json:"time_span"`
	SyncStatus int    `json:"sync_status"`
	ServerID   int    `json:"server_id"`
	UserID     int    `json:"user_id"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// AddTimelineLog holds input for inserting a new log row.
type AddTimelineLog struct {
	Content    string
	TimeSpan   int
	SyncStatus int
	ServerID   int
	UserID     int
	CreatedAt  string
}

// Database wraps a SQLite connection.
type Database struct {
	mu   sync.Mutex
	conn *sql.DB
}

// Open initializes the SQLite database inside dir.
func Open(dir string) (*Database, error) {
	p := filepath.Join(dir, "tomato-clock.db")
	conn, err := sql.Open("sqlite", p)
	if err != nil {
		return nil, err
	}
	pragmas := []string{
		`PRAGMA journal_mode=WAL`,
		`PRAGMA busy_timeout=5000`,
	}
	for _, stmt := range pragmas {
		if _, err := conn.Exec(stmt); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	schema := `CREATE TABLE IF NOT EXISTS TimelineLogs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		content TEXT NOT NULL DEFAULT '',
		time_span INTEGER NOT NULL,
		sync_status INTEGER NOT NULL DEFAULT 1,
		server_id INTEGER NOT NULL DEFAULT 0,
		user_id INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE INDEX IF NOT EXISTS idx_timeline_logs_created_at ON TimelineLogs(created_at);
	CREATE INDEX IF NOT EXISTS idx_timeline_logs_sync_status ON TimelineLogs(sync_status);`
	if _, err := conn.Exec(schema); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Database{conn: conn}, nil
}

// Close closes the underlying SQLite connection.
func (d *Database) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil
	}
	return d.conn.Close()
}

// Add inserts a timeline log row using local time consistently.
func (d *Database) Add(log AddTimelineLog) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	ts := log.CreatedAt
	if ts == "" {
		ts = time.Now().Format(TimeLayout)
	}
	_, err := d.conn.Exec(
		`INSERT INTO TimelineLogs (content, time_span, sync_status, server_id, user_id, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		log.Content, log.TimeSpan, log.SyncStatus, log.ServerID, log.UserID, ts, ts,
	)
	return err
}

// GetByDate returns logs whose local date matches YYYY-MM-DD, ordered ascending.
// Uses an index-friendly half-open range query instead of DATE(created_at).
func (d *Database) GetByDate(date string) ([]TimelineLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	day, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil {
		rows, qerr := d.conn.Query(
			`SELECT id, content, time_span, sync_status, server_id, user_id, created_at, updated_at
			 FROM TimelineLogs
			 WHERE DATE(created_at) = ?
			 ORDER BY created_at ASC`,
			date,
		)
		if qerr != nil {
			return nil, qerr
		}
		defer rows.Close()
		return scanLogs(rows)
	}
	start := day.Format(TimeLayout)
	end := day.AddDate(0, 0, 1).Format(TimeLayout)
	rows, err := d.conn.Query(
		`SELECT id, content, time_span, sync_status, server_id, user_id, created_at, updated_at
		 FROM TimelineLogs
		 WHERE created_at >= ? AND created_at < ?
		 ORDER BY created_at ASC`,
		start, end,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows)
}

// GetUnsynced returns all logs with sync_status != 0, ordered oldest first.
func (d *Database) GetUnsynced() ([]TimelineLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.conn.Query(
		`SELECT id, content, time_span, sync_status, server_id, user_id, created_at, updated_at
		 FROM TimelineLogs
		 WHERE sync_status != 0
		 ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows)
}

// MarkSynced marks a log as synced with the given server ID using local time.
func (d *Database) MarkSynced(id int64, serverID int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now().Format(TimeLayout)
	_, err := d.conn.Exec(
		`UPDATE TimelineLogs SET sync_status = 0, server_id = ?, updated_at = ? WHERE id = ?`,
		serverID, now, id,
	)
	return err
}

// Delete removes a single timeline log by ID.
func (d *Database) Delete(id int64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec(`DELETE FROM TimelineLogs WHERE id = ?`, id)
	return err
}

// ClearAll deletes all timeline logs.
func (d *Database) ClearAll() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, err := d.conn.Exec(`DELETE FROM TimelineLogs`)
	return err
}

// GetLatest returns up to 50 most recent logs.
func (d *Database) GetLatest() ([]TimelineLog, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.conn.Query(
		`SELECT id, content, time_span, sync_status, server_id, user_id, created_at, updated_at
		 FROM TimelineLogs
		 ORDER BY created_at DESC
		 LIMIT 50`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLogs(rows)
}

// GetLatestContents returns up to limit distinct non-empty log contents ordered by most recent use.
func (d *Database) GetLatestContents(limit int) ([]string, error) {
	if limit <= 0 {
		limit = 6
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	rows, err := d.conn.Query(
		`SELECT content
		 FROM TimelineLogs
		 WHERE TRIM(content) != ''
		 GROUP BY content
		 ORDER BY MAX(created_at) DESC
		 LIMIT ?`,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func scanLogs(rows *sql.Rows) ([]TimelineLog, error) {
	var logs []TimelineLog
	for rows.Next() {
		var l TimelineLog
		if err := rows.Scan(&l.ID, &l.Content, &l.TimeSpan, &l.SyncStatus, &l.ServerID, &l.UserID, &l.CreatedAt, &l.UpdatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}
