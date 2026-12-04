package quota

import (
	"database/sql"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

const cacheTTL = 5 * time.Minute

var quotaSchemaMu sync.Mutex
var quotaSchemaDone = map[string]bool{}

// Cache stores one snapshot per provider and appends observation history.
type Cache struct {
	Path string
}

func NewCache(dataDir string) *Cache {
	return &Cache{Path: filepath.Join(dataDir, "tokenpulse.db")}
}

func (c *Cache) open() (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+c.Path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	quotaSchemaMu.Lock()
	defer quotaSchemaMu.Unlock()
	if !quotaSchemaDone[c.Path] {
		if err := ensureQuotaSchema(db); err != nil {
			db.Close()
			return nil, err
		}
		quotaSchemaDone[c.Path] = true
	}
	return db, nil
}

type Cached struct {
	Provider   string
	ObservedAt time.Time
	ExpiresAt  time.Time
	Snapshot   provider.QuotaSnapshot
}

// LoadAny returns the last snapshot even when expired; a failed fetch shows it
// next to the error.
func (c *Cache) LoadAny(providerID string) (*Cached, error) {
	db, err := c.open()
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var observed, expires, fetched, raw string
	err = db.QueryRow(`SELECT observed_at, expires_at, fetched_at, snapshot_json FROM quota_cache WHERE provider = ?1`, providerID).
		Scan(&observed, &expires, &fetched, &raw)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var snapshot provider.QuotaSnapshot
	if err := snapshot.UnmarshalCacheJSON([]byte(raw)); err != nil {
		return nil, err
	}
	observedAt, err := time.Parse(time.RFC3339Nano, observed)
	if err != nil {
		return nil, err
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, expires)
	if err != nil {
		return nil, err
	}
	return &Cached{Provider: providerID, ObservedAt: observedAt, ExpiresAt: expiresAt, Snapshot: snapshot}, nil
}

// Save overwrites the provider's cache entry and appends history.
func (c *Cache) Save(providerID string, observedAt time.Time, snapshot *provider.QuotaSnapshot) error {
	db, err := c.open()
	if err != nil {
		return err
	}
	defer db.Close()
	expires := observedAt.Add(cacheTTL)
	raw, err := snapshot.MarshalCacheJSON()
	if err != nil {
		return err
	}
	if _, err := db.Exec(`INSERT INTO quota_cache (provider, observed_at, expires_at, fetched_at, snapshot_json)
        VALUES (?1, ?2, ?3, ?4, ?5)
        ON CONFLICT(provider) DO UPDATE SET observed_at = excluded.observed_at,
            expires_at = excluded.expires_at, fetched_at = excluded.fetched_at,
            snapshot_json = excluded.snapshot_json`,
		providerID, observedAt.Format(time.RFC3339Nano), expires.Format(time.RFC3339Nano),
		snapshot.FetchedAt.Format(time.RFC3339Nano), string(raw)); err != nil {
		return err
	}
	return c.RecordSnapshot(providerID, observedAt, snapshot)
}

// Forget drops the provider's cached snapshot but keeps observation history.
func (c *Cache) Forget(providerID string) error {
	db, err := c.open()
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`DELETE FROM quota_cache WHERE provider = ?1`, providerID)
	return err
}

// RecordSnapshot appends one observation row per window plus credits.
func (c *Cache) RecordSnapshot(providerID string, observedAt time.Time, snapshot *provider.QuotaSnapshot) error {
	db, err := c.open()
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO quota_observations (
        provider, observed_at, fetched_at, plan, account, window_label, model_family,
        used_percent, resets_at, period_duration_ms) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	for _, window := range snapshot.Windows {
		var resets any
		if window.ResetsAt != nil {
			resets = window.ResetsAt.Format(time.RFC3339Nano)
		}
		if _, err := stmt.Exec(providerID, observedAt.Format(time.RFC3339Nano),
			snapshot.FetchedAt.Format(time.RFC3339Nano), nullable(snapshot.Plan), nullable(snapshot.Account),
			window.Label, nullable(window.Family), window.UsedPercent, resets, window.PeriodMs); err != nil {
			stmt.Close()
			return err
		}
	}
	stmt.Close()
	if snapshot.Credits != nil {
		if _, err := tx.Exec(`INSERT INTO quota_credit_observations (provider, observed_at, used, credit_limit, currency)
            VALUES (?, ?, ?, ?, ?)`, providerID, observedAt.Format(time.RFC3339Nano),
			snapshot.Credits.Used, snapshot.Credits.Limit, snapshot.Credits.Currency); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecordFailure appends one failed poll.
func (c *Cache) RecordFailure(providerID string, observedAt time.Time, message string) error {
	db, err := c.open()
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec("INSERT INTO quota_fetch_failures (provider, observed_at, error) VALUES (?, ?, ?)",
		providerID, observedAt.Format(time.RFC3339Nano), message)
	return err
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func ensureQuotaSchema(db *sql.DB) error {
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS quota_cache (
    provider TEXT PRIMARY KEY,
    observed_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    snapshot_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS quota_observations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider TEXT NOT NULL,
    observed_at TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    plan TEXT,
    account TEXT,
    window_label TEXT NOT NULL,
    model_family TEXT,
    used_percent REAL NOT NULL,
    resets_at TEXT,
    period_duration_ms INTEGER
);
CREATE TABLE IF NOT EXISTS quota_credit_observations (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider TEXT NOT NULL,
    observed_at TEXT NOT NULL,
    used REAL NOT NULL,
    credit_limit REAL,
    currency TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS quota_fetch_failures (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    provider TEXT NOT NULL,
    observed_at TEXT NOT NULL,
    error TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS keeper_executions (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    agent TEXT NOT NULL,
    trigger_type TEXT NOT NULL,
    executed_at TEXT NOT NULL,
    model TEXT NOT NULL,
    prompt TEXT NOT NULL,
    command TEXT NOT NULL,
    duration_ms INTEGER NOT NULL,
    success INTEGER NOT NULL,
    exit_code INTEGER,
    output_snippet TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS quota_daily_summary (
    date TEXT NOT NULL,
    provider TEXT NOT NULL,
    window_label TEXT NOT NULL,
    model_family TEXT,
    sample_count INTEGER NOT NULL,
    avg_used_percent REAL NOT NULL,
    max_used_percent REAL NOT NULL,
    exhausted_samples INTEGER NOT NULL,
    PRIMARY KEY (date, provider, window_label, model_family)
);
CREATE TABLE IF NOT EXISTS quota_credit_daily_summary (
    date TEXT NOT NULL,
    provider TEXT NOT NULL,
    sample_count INTEGER NOT NULL,
    max_used REAL NOT NULL,
    PRIMARY KEY (date, provider)
);
CREATE TABLE IF NOT EXISTS quota_failure_daily_summary (
    date TEXT NOT NULL,
    provider TEXT NOT NULL,
    failure_count INTEGER NOT NULL,
    PRIMARY KEY (date, provider)
);
CREATE TABLE IF NOT EXISTS keeper_monthly_summary (
    month TEXT NOT NULL,
    agent TEXT NOT NULL,
    total_runs INTEGER NOT NULL,
    success_runs INTEGER NOT NULL,
    failed_runs INTEGER NOT NULL,
    PRIMARY KEY (month, agent)
);
CREATE TABLE IF NOT EXISTS cache_state (
    key TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_quota_observations_provider_time ON quota_observations(provider, observed_at);
CREATE INDEX IF NOT EXISTS idx_quota_observations_window_time ON quota_observations(provider, window_label, observed_at);
CREATE INDEX IF NOT EXISTS idx_quota_observations_family_time ON quota_observations(provider, model_family, observed_at);
CREATE INDEX IF NOT EXISTS idx_quota_credit_observations_provider_time ON quota_credit_observations(provider, observed_at);
CREATE INDEX IF NOT EXISTS idx_quota_fetch_failures_provider_time ON quota_fetch_failures(provider, observed_at);
CREATE INDEX IF NOT EXISTS idx_keeper_executions_time ON keeper_executions(executed_at);
CREATE INDEX IF NOT EXISTS idx_keeper_executions_agent_time ON keeper_executions(agent, executed_at);
`); err != nil {
		return err
	}
	var version int
	_ = db.QueryRow("PRAGMA user_version").Scan(&version)
	if version < 2 {
		var count int
		_ = db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('quota_observations') WHERE name = 'model_family'").Scan(&count)
		if count == 0 {
			_, _ = db.Exec("ALTER TABLE quota_observations ADD COLUMN model_family TEXT;")
		}
		if _, err := db.Exec("PRAGMA user_version = 2;"); err != nil {
			return err
		}
	}
	if version < 3 {
		if _, err := db.Exec("PRAGMA user_version = 3;"); err != nil {
			return err
		}
	}
	if err := addColumn(db, "quota_observations", "model_family", "TEXT"); err != nil {
		return err
	}
	return nil
}

func addColumn(db *sql.DB, table, column, kind string) error {
	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM pragma_table_info(?1) WHERE name = ?2", table, column).Scan(&count)
	if count > 0 {
		return nil
	}
	_, err := db.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + kind)
	return err
}

// FetchResult is one provider's poll outcome: a snapshot, an error, both, or
// an explicit absence that clears anything a previous poll published.
type FetchResult struct {
	Provider  string
	Snapshot  *provider.QuotaSnapshot
	Err       error
	Absent    bool
	FetchedAt time.Time
}

// FetchAll polls every enabled provider in parallel, saves successes, keeps
// the previous snapshot of a failed provider, and marks providers that report
// nothing as absent.
func FetchAll(dataDir string, fetchers []Fetcher) []FetchResult {
	cache := NewCache(dataDir)
	type outcome struct {
		index    int
		snapshot *provider.QuotaSnapshot
		err      error
	}
	results := make(chan outcome, len(fetchers))
	for i, fetcher := range fetchers {
		go func(index int, f Fetcher) {
			snapshot, err := f.Fetch()
			results <- outcome{index: index, snapshot: snapshot, err: err}
		}(i, fetcher)
	}
	out := make([]FetchResult, len(fetchers))
	now := time.Now().UTC()
	for range fetchers {
		result := <-results
		fetcher := fetchers[result.index]
		entry := FetchResult{Provider: fetcher.ProviderID(), Err: result.err, FetchedAt: now}
		if result.err == nil && result.snapshot == nil {
			// The provider has nothing to report (for example, no subscription
			// on this account); the runtime clears any data an earlier poll left.
			entry.Absent = true
			out[result.index] = entry
			continue
		}
		if result.snapshot != nil {
			Normalize(result.snapshot)
			entry.Snapshot = result.snapshot
			_ = cache.Save(fetcher.ProviderID(), now, result.snapshot)
		} else {
			_ = cache.RecordFailure(fetcher.ProviderID(), now, errorText(result.err))
			if cached, _ := cache.LoadAny(fetcher.ProviderID()); cached != nil {
				entry.Snapshot = &cached.Snapshot
			}
		}
		out[result.index] = entry
	}
	return out
}

func errorText(err error) string {
	if err == nil {
		return "unknown error"
	}
	return err.Error()
}

// Compact rolls aged history into daily and monthly summaries. It runs at most
// once per local day and keeps 30 days of raw quota history and 90 days of raw
// keeper executions.
func (c *Cache) Compact(now time.Time) error {
	db, err := c.open()
	if err != nil {
		return err
	}
	defer db.Close()
	today := now.Local().Format("2006-01-02")
	var last string
	if err := db.QueryRow("SELECT value FROM cache_state WHERE key = 'compaction_date'").Scan(&last); err == nil && last == today {
		return nil
	}
	quotaCutoff := now.UTC().AddDate(0, 0, -30).Format(time.RFC3339Nano)
	keeperCutoff := now.AddDate(0, 0, -90).Format(time.RFC3339Nano)

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	type observationKey struct{ date, provider, label, family string }
	type observation struct {
		count   int64
		sum     float64
		max     float64
		exhaust int64
	}
	observations := map[observationKey]*observation{}
	rows, err := tx.Query(`SELECT provider, observed_at, window_label, COALESCE(model_family, ''), used_percent
        FROM quota_observations WHERE observed_at < ?1`, quotaCutoff)
	if err != nil {
		return err
	}
	for rows.Next() {
		var provider, observedAt, label, family string
		var used float64
		if err := rows.Scan(&provider, &observedAt, &label, &family, &used); err != nil {
			rows.Close()
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, observedAt)
		if err != nil {
			continue
		}
		key := observationKey{at.Local().Format("2006-01-02"), provider, label, family}
		entry := observations[key]
		if entry == nil {
			entry = &observation{}
			observations[key] = entry
		}
		entry.count++
		entry.sum += used
		if used > entry.max {
			entry.max = used
		}
		if used >= 100 {
			entry.exhaust++
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for key, entry := range observations {
		if _, err := tx.Exec(`INSERT INTO quota_daily_summary
            (date, provider, window_label, model_family, sample_count, avg_used_percent, max_used_percent, exhausted_samples)
            VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)
            ON CONFLICT(date, provider, window_label, model_family) DO UPDATE SET
                avg_used_percent = (quota_daily_summary.avg_used_percent * quota_daily_summary.sample_count + excluded.avg_used_percent * excluded.sample_count) /
                    (quota_daily_summary.sample_count + excluded.sample_count),
                sample_count = quota_daily_summary.sample_count + excluded.sample_count,
                max_used_percent = MAX(quota_daily_summary.max_used_percent, excluded.max_used_percent),
                exhausted_samples = quota_daily_summary.exhausted_samples + excluded.exhausted_samples`,
			key.date, key.provider, key.label, key.family, entry.count, entry.sum/float64(entry.count), entry.max, entry.exhaust); err != nil {
			return err
		}
	}

	type creditKey struct{ date, provider string }
	type credit struct {
		count int64
		max   float64
	}
	credits := map[creditKey]*credit{}
	rows, err = tx.Query(`SELECT provider, observed_at, used FROM quota_credit_observations WHERE observed_at < ?1`, quotaCutoff)
	if err != nil {
		return err
	}
	for rows.Next() {
		var provider, observedAt string
		var used float64
		if err := rows.Scan(&provider, &observedAt, &used); err != nil {
			rows.Close()
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, observedAt)
		if err != nil {
			continue
		}
		key := creditKey{at.Local().Format("2006-01-02"), provider}
		entry := credits[key]
		if entry == nil {
			entry = &credit{}
			credits[key] = entry
		}
		entry.count++
		if used > entry.max {
			entry.max = used
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for key, entry := range credits {
		if _, err := tx.Exec(`INSERT INTO quota_credit_daily_summary (date, provider, sample_count, max_used)
            VALUES (?1, ?2, ?3, ?4)
            ON CONFLICT(date, provider) DO UPDATE SET
                sample_count = quota_credit_daily_summary.sample_count + excluded.sample_count,
                max_used = MAX(quota_credit_daily_summary.max_used, excluded.max_used)`,
			key.date, key.provider, entry.count, entry.max); err != nil {
			return err
		}
	}

	failures := map[creditKey]int64{}
	rows, err = tx.Query(`SELECT provider, observed_at FROM quota_fetch_failures WHERE observed_at < ?1`, quotaCutoff)
	if err != nil {
		return err
	}
	for rows.Next() {
		var provider, observedAt string
		if err := rows.Scan(&provider, &observedAt); err != nil {
			rows.Close()
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, observedAt)
		if err != nil {
			continue
		}
		failures[creditKey{at.Local().Format("2006-01-02"), provider}]++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for key, count := range failures {
		if _, err := tx.Exec(`INSERT INTO quota_failure_daily_summary (date, provider, failure_count)
            VALUES (?1, ?2, ?3)
            ON CONFLICT(date, provider) DO UPDATE SET
                failure_count = quota_failure_daily_summary.failure_count + excluded.failure_count`,
			key.date, key.provider, count); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(`DELETE FROM quota_observations WHERE observed_at < ?1`, quotaCutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM quota_credit_observations WHERE observed_at < ?1`, quotaCutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM quota_fetch_failures WHERE observed_at < ?1`, quotaCutoff); err != nil {
		return err
	}

	type keeperKey struct{ month, agent string }
	type keeperCounts struct{ total, success, failed int64 }
	keepers := map[keeperKey]*keeperCounts{}
	rows, err = tx.Query(`SELECT agent, executed_at, success FROM keeper_executions WHERE executed_at < ?1`, keeperCutoff)
	if err != nil {
		return err
	}
	for rows.Next() {
		var agent, executedAt string
		var success int
		if err := rows.Scan(&agent, &executedAt, &success); err != nil {
			rows.Close()
			return err
		}
		at, err := time.Parse(time.RFC3339Nano, executedAt)
		if err != nil {
			continue
		}
		key := keeperKey{at.Local().Format("2006-01"), agent}
		entry := keepers[key]
		if entry == nil {
			entry = &keeperCounts{}
			keepers[key] = entry
		}
		entry.total++
		if success != 0 {
			entry.success++
		} else {
			entry.failed++
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for key, entry := range keepers {
		if _, err := tx.Exec(`INSERT INTO keeper_monthly_summary (month, agent, total_runs, success_runs, failed_runs)
            VALUES (?1, ?2, ?3, ?4, ?5)
            ON CONFLICT(month, agent) DO UPDATE SET
                total_runs = keeper_monthly_summary.total_runs + excluded.total_runs,
                success_runs = keeper_monthly_summary.success_runs + excluded.success_runs,
                failed_runs = keeper_monthly_summary.failed_runs + excluded.failed_runs`,
			key.month, key.agent, entry.total, entry.success, entry.failed); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`DELETE FROM keeper_executions WHERE executed_at < ?1`, keeperCutoff); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO cache_state (key, value) VALUES ('compaction_date', ?1)
        ON CONFLICT(key) DO UPDATE SET value = excluded.value`, today); err != nil {
		return err
	}
	return tx.Commit()
}
