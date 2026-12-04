package quota

import (
	"testing"
	"time"
)

// Protects quota-providers.md "History compaction": aged raw rows roll up into
// daily summaries and are pruned, while recent rows stay.
func TestCompactQuotaCutoffUsesUTC(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir)
	db, err := cache.open()
	if err != nil {
		t.Fatal(err)
	}
	zone := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, zone)
	younger := time.Date(2026, 10, 26, 5, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	older := time.Date(2026, 10, 26, 3, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO quota_observations
        (provider, observed_at, fetched_at, plan, account, window_label, model_family, used_percent, resets_at, period_duration_ms)
        VALUES ('claude', ?1, ?1, 'max', 'a', 'Session (5h)', 'Sonnet', 40, NULL, NULL),
               ('claude', ?2, ?2, 'max', 'a', 'Session (5h)', 'Sonnet', 60, NULL, NULL)`, younger, older); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if err := cache.Compact(now); err != nil {
		t.Fatal(err)
	}
	db, err = cache.open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM quota_observations WHERE observed_at = ?1", younger).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatal("compaction removed a quota observation younger than 30 UTC days")
	}
}

func TestCompactRollsUpAgedHistory(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir)
	db, err := cache.open()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	old := now.AddDate(0, 0, -31).Format(time.RFC3339Nano)
	recent := now.AddDate(0, 0, -1).Format(time.RFC3339Nano)
	if _, err := db.Exec(`INSERT INTO quota_observations
        (provider, observed_at, fetched_at, plan, account, window_label, model_family, used_percent, resets_at, period_duration_ms)
        VALUES ('claude', ?1, ?1, 'max', 'a', 'Session (5h)', 'Sonnet', 40, NULL, NULL),
               ('claude', ?1, ?1, 'max', 'a', 'Session (5h)', 'Sonnet', 60, NULL, NULL),
               ('claude', ?2, ?2, 'max', 'a', 'Session (5h)', 'Sonnet', 20, NULL, NULL)`, old, recent); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO keeper_executions
        (agent, trigger_type, executed_at, model, prompt, command, duration_ms, success, exit_code, output_snippet)
        VALUES ('claude', 'daily', ?1, 'm', 'p', 'c', 1, 1, 0, ''),
               ('claude', 'daily', ?1, 'm', 'p', 'c', 1, 0, 1, '')`, now.AddDate(0, 0, -91).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if err := cache.Compact(now); err != nil {
		t.Fatal(err)
	}
	db, err = cache.open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var samples int
	var avg, max float64
	if err := db.QueryRow(`SELECT sample_count, avg_used_percent, max_used_percent FROM quota_daily_summary
        WHERE provider = 'claude' AND window_label = 'Session (5h)'`).Scan(&samples, &avg, &max); err != nil {
		t.Fatal(err)
	}
	if samples != 2 || avg != 50 || max != 60 {
		t.Fatalf("daily summary = samples %d avg %v max %v", samples, avg, max)
	}
	var raw int
	if err := db.QueryRow("SELECT COUNT(*) FROM quota_observations").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != 1 {
		t.Fatalf("raw observations after compaction = %d, want 1", raw)
	}
	var runs, successes, failures int
	if err := db.QueryRow(`SELECT total_runs, success_runs, failed_runs FROM keeper_monthly_summary WHERE agent = 'claude'`).
		Scan(&runs, &successes, &failures); err != nil {
		t.Fatal(err)
	}
	if runs != 2 || successes != 1 || failures != 1 {
		t.Fatalf("keeper summary = %d/%d/%d", runs, successes, failures)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM keeper_executions").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if raw != 0 {
		t.Fatalf("raw keeper executions after compaction = %d, want 0", raw)
	}
}
