package main

import (
	"database/sql"
	"encoding/json"
	"time"
)

// The load test tool keeps its configurations and their runs in the same
// database as the SSH connections.

func (s *appStore) initLoadTest() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS lt_config (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			proto INTEGER NOT NULL DEFAULT 0,
			target TEXT NOT NULL DEFAULT '',
			method TEXT NOT NULL DEFAULT 'GET',
			headers TEXT NOT NULL DEFAULT '',
			body TEXT NOT NULL DEFAULT '',
			concurrency INTEGER NOT NULL DEFAULT 10,
			duration INTEGER NOT NULL DEFAULT 10,
			total INTEGER NOT NULL DEFAULT 0,
			rate INTEGER NOT NULL DEFAULT 0,
			timeout INTEGER NOT NULL DEFAULT 5000,
			wait_reply INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL DEFAULT 0,
			updated_at INTEGER NOT NULL DEFAULT 0
		)`,
		`CREATE TABLE IF NOT EXISTS lt_run (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			config_id INTEGER NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			proto INTEGER NOT NULL DEFAULT 0,
			started_at INTEGER NOT NULL DEFAULT 0,
			duration_ms INTEGER NOT NULL DEFAULT 0,
			total INTEGER NOT NULL DEFAULT 0,
			ok INTEGER NOT NULL DEFAULT 0,
			fail INTEGER NOT NULL DEFAULT 0,
			rps REAL NOT NULL DEFAULT 0,
			min_ms REAL NOT NULL DEFAULT 0,
			avg_ms REAL NOT NULL DEFAULT 0,
			p50 REAL NOT NULL DEFAULT 0,
			p90 REAL NOT NULL DEFAULT 0,
			p99 REAL NOT NULL DEFAULT 0,
			max_ms REAL NOT NULL DEFAULT 0,
			bytes_in INTEGER NOT NULL DEFAULT 0,
			bytes_out INTEGER NOT NULL DEFAULT 0,
			status_json TEXT NOT NULL DEFAULT '{}',
			errors_json TEXT NOT NULL DEFAULT '[]',
			timeline_json TEXT NOT NULL DEFAULT '[]'
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	// Added after the first release: its absence is not an error.
	_, _ = s.db.Exec(`ALTER TABLE lt_config ADD COLUMN ui_state TEXT NOT NULL DEFAULT ''`)
	_, _ = s.db.Exec(`ALTER TABLE lt_run ADD COLUMN log_path TEXT NOT NULL DEFAULT ''`)
	return nil
}

// ltConfigs lists the saved configurations, newest first.
func (s *appStore) ltConfigs() []ltConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, name, proto, target, method, headers, body, concurrency,
		duration, total, rate, timeout, wait_reply, created_at, updated_at, ui_state
		FROM lt_config ORDER BY id DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ltConfig
	for rows.Next() {
		var c ltConfig
		var wait, created, updated int64
		var uiState string
		if err := rows.Scan(&c.ID, &c.Name, &c.Proto, &c.Target, &c.Method, &c.Headers, &c.Body,
			&c.Concurrency, &c.Duration, &c.Total, &c.Rate, &c.Timeout, &wait, &created, &updated,
			&uiState); err != nil {
			continue
		}
		restoreEditors(&c, uiState)
		c.WaitReply = wait != 0
		c.CreatedAt = time.Unix(created, 0)
		c.UpdatedAt = time.Unix(updated, 0)
		out = append(out, c)
	}
	return out
}

func (s *appStore) ltSaveConfig(c ltConfig) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	wait := 0
	if c.WaitReply {
		wait = 1
	}
	state := editorsState(c)
	if c.ID != 0 {
		_, err := s.db.Exec(`UPDATE lt_config SET name = ?, proto = ?, target = ?, method = ?,
			headers = ?, body = ?, concurrency = ?, duration = ?, total = ?, rate = ?, timeout = ?,
			wait_reply = ?, updated_at = ?, ui_state = ? WHERE id = ?`,
			c.Name, c.Proto, c.Target, c.Method, c.Headers, c.Body, c.Concurrency, c.Duration,
			c.Total, c.Rate, c.Timeout, wait, now, state, c.ID)
		return c.ID, err
	}
	res, err := s.db.Exec(`INSERT INTO lt_config (name, proto, target, method, headers, body,
		concurrency, duration, total, rate, timeout, wait_reply, created_at, updated_at, ui_state)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Name, c.Proto, c.Target, c.Method, c.Headers, c.Body, c.Concurrency, c.Duration,
		c.Total, c.Rate, c.Timeout, wait, now, now, state)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ltDeleteConfig removes a configuration and every run it made.
func (s *appStore) ltDeleteConfig(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.db.Exec(`DELETE FROM lt_run WHERE config_id = ?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM lt_config WHERE id = ?`, id)
	return err
}

// ltSaveRun keeps the report of a run.
func (s *appStore) ltSaveRun(configID int64, name string, proto int, r ltResult) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	status, _ := json.Marshal(r.Status)
	errs, _ := json.Marshal(r.Errors)
	timeline, _ := json.Marshal(r.Timeline)
	res, err := s.db.Exec(`INSERT INTO lt_run (config_id, name, proto, started_at, duration_ms,
		total, ok, fail, rps, min_ms, avg_ms, p50, p90, p99, max_ms, bytes_in, bytes_out,
		status_json, errors_json, timeline_json, log_path)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		configID, name, proto, r.StartedAt.Unix(), r.Duration.Milliseconds(),
		r.Total, r.OK, r.Fail, r.RPS, r.MinMS, r.AvgMS, r.P50, r.P90, r.P99, r.MaxMS,
		r.BytesIn, r.BytesOut, string(status), string(errs), string(timeline), r.LogPath)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ltRun is a stored report.
type ltRun struct {
	ID       int64
	ConfigID int64
	Name     string
	Proto    int
	Result   ltResult
}

func (s *appStore) ltRuns(configID int64, limit int) []ltRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, config_id, name, proto, started_at, duration_ms,
		total, ok, fail, rps, min_ms, avg_ms, p50, p90, p99, max_ms, bytes_in, bytes_out,
		status_json, errors_json, timeline_json, log_path
		FROM lt_run WHERE config_id = ? ORDER BY id DESC LIMIT ?`, configID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ltRun
	for rows.Next() {
		var run ltRun
		var started, dur int64
		var status, errs, timeline string
		if err := rows.Scan(&run.ID, &run.ConfigID, &run.Name, &run.Proto, &started, &dur,
			&run.Result.Total, &run.Result.OK, &run.Result.Fail, &run.Result.RPS,
			&run.Result.MinMS, &run.Result.AvgMS, &run.Result.P50, &run.Result.P90,
			&run.Result.P99, &run.Result.MaxMS, &run.Result.BytesIn, &run.Result.BytesOut,
			&status, &errs, &timeline, &run.Result.LogPath); err != nil {
			continue
		}
		run.Result.StartedAt = time.Unix(started, 0)
		run.Result.Duration = time.Duration(dur) * time.Millisecond
		_ = json.Unmarshal([]byte(status), &run.Result.Status)
		_ = json.Unmarshal([]byte(errs), &run.Result.Errors)
		_ = json.Unmarshal([]byte(timeline), &run.Result.Timeline)
		out = append(out, run)
	}
	return out
}

func (s *appStore) ltDeleteRun(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.Exec(`DELETE FROM lt_run WHERE id = ?`, id)
	return err
}

// ltAllRuns lists the latest runs of every configuration, for the history.
func (s *appStore) ltAllRuns(limit int) []ltRun {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.Query(`SELECT id, config_id, name, proto, started_at, duration_ms,
		total, ok, fail, rps, p50, p90, p99
		FROM lt_run ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []ltRun
	for rows.Next() {
		var run ltRun
		var started, dur int64
		if err := rows.Scan(&run.ID, &run.ConfigID, &run.Name, &run.Proto, &started, &dur,
			&run.Result.Total, &run.Result.OK, &run.Result.Fail, &run.Result.RPS,
			&run.Result.P50, &run.Result.P90, &run.Result.P99); err != nil {
			continue
		}
		run.Result.StartedAt = time.Unix(started, 0)
		run.Result.Duration = time.Duration(dur) * time.Millisecond
		out = append(out, run)
	}
	return out
}

// ltRunByID reads one report whole.
func (s *appStore) ltRunByID(id int64) (ltRun, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var run ltRun
	var started, dur int64
	var status, errs, timeline string
	err := s.db.QueryRow(`SELECT id, config_id, name, proto, started_at, duration_ms,
		total, ok, fail, rps, min_ms, avg_ms, p50, p90, p99, max_ms, bytes_in, bytes_out,
		status_json, errors_json, timeline_json, log_path FROM lt_run WHERE id = ?`, id).
		Scan(&run.ID, &run.ConfigID, &run.Name, &run.Proto, &started, &dur,
			&run.Result.Total, &run.Result.OK, &run.Result.Fail, &run.Result.RPS,
			&run.Result.MinMS, &run.Result.AvgMS, &run.Result.P50, &run.Result.P90,
			&run.Result.P99, &run.Result.MaxMS, &run.Result.BytesIn, &run.Result.BytesOut,
			&status, &errs, &timeline, &run.Result.LogPath)
	if err != nil {
		return ltRun{}, false
	}
	run.Result.StartedAt = time.Unix(started, 0)
	run.Result.Duration = time.Duration(dur) * time.Millisecond
	_ = json.Unmarshal([]byte(status), &run.Result.Status)
	_ = json.Unmarshal([]byte(errs), &run.Result.Errors)
	_ = json.Unmarshal([]byte(timeline), &run.Result.Timeline)
	return run, true
}

var _ = sql.ErrNoRows

// ltEditors is the page's key/value state, kept beside the configuration.
type ltEditors struct {
	Headers  []kvPair `json:"headers"`
	Body     []kvPair `json:"body"`
	BodyMode int      `json:"body_mode"`
}

func editorsState(c ltConfig) string {
	data, err := json.Marshal(ltEditors{Headers: c.HeaderKV, Body: c.BodyKV, BodyMode: c.BodyMode})
	if err != nil {
		return ""
	}
	return string(data)
}

func restoreEditors(c *ltConfig, state string) {
	if state == "" {
		return
	}
	var e ltEditors
	if err := json.Unmarshal([]byte(state), &e); err != nil {
		return
	}
	c.HeaderKV, c.BodyKV, c.BodyMode = e.Headers, e.Body, e.BodyMode
}
