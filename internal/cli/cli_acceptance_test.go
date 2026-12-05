package cli

import (
	"bytes"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/config"
	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

func TestAcceptanceDailyCSVAggregatesByDateAndSource(t *testing.T) {
	dir := t.TempDir()
	store := usage.NewStore(filepath.Join(dir, "usage.db"))
	ts := time.Date(2026, 11, 25, 10, 0, 0, 0, time.Local).UnixMilli()
	msgs := []provider.UnifiedMessage{
		provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1", ts, provider.TokenBreakdown{Input: 100, Output: 50}),
		provider.NewMessage("claude", "claude-opus-4-6", "anthropic", "s1", "k2", ts+1000, provider.TokenBreakdown{Input: 200, Output: 100}),
		provider.NewMessage("claude", "claude-opus-4-6", "anthropic", "s2", "k3", ts+2000, provider.TokenBreakdown{Input: 50, Output: 50}),
	}
	if _, err := store.IngestMessages(msgs, func(string, string, string, provider.TokenBreakdown) (float64, bool) {
		return 0.1, true
	}); err != nil {
		t.Fatal(err)
	}

	rows, err := store.LoadDailyRows(nil, nil, []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := writeDailyCSV(&buf, rows); err != nil {
		t.Fatal(err)
	}
	records, err := csv.NewReader(strings.NewReader(buf.String())).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("daily CSV emitted %d data rows for one (date, source), want 1: %#v", len(records)-1, records)
	}
	if records[1][2] != "550" || records[1][8] != "3" || records[1][9] != "2" {
		t.Fatalf("daily CSV row = %#v, want total=550 messages=3 sessions=2", records[1])
	}
}

func TestAcceptanceCSVAndJSONConflict(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	cfgPath := filepath.Join(dir, "config.toml")
	t.Setenv("TOKENPULSE_CONFIG_PATH", cfgPath)
	cfg := config.Default()
	if err := config.NewWithPath(cfgPath).Save(&cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := usage.NewStore(filepath.Join(dir, "usage.db")).Open(); err != nil {
		t.Fatal(err)
	}

	err := run([]string{"--no-scan", "--csv", "daily", "--json"})
	if err == nil {
		t.Fatal("expected error when --csv and --json are both supplied, got nil")
	}
}

func TestAcceptanceNoScanMigratesOldSchema(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_ENV", "test")
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	cfgPath := filepath.Join(dir, "config.toml")
	t.Setenv("TOKENPULSE_CONFIG_PATH", cfgPath)
	cfg := config.Default()
	if err := config.NewWithPath(cfgPath).Save(&cfg); err != nil {
		t.Fatal(err)
	}

	seed := filepath.Join(dir, "seed.db")
	store := usage.NewStore(seed)
	now := time.Now()
	if _, err := store.IngestMessages([]provider.UnifiedMessage{
		provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1",
			now.UnixMilli(), provider.TokenBreakdown{Input: 100, Output: 50}),
	}, func(string, string, string, provider.TokenBreakdown) (float64, bool) {
		return 0.1, true
	}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DROP TABLE daily_session_usage"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatal(err)
	}
	db.Close()
	content, err := os.ReadFile(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "usage.db"), content, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := run([]string{"--no-scan", "--no-tui"}); err != nil {
		t.Fatalf("--no-scan on an old schema: %v", err)
	}
}

func TestAcceptanceDateWithoutRawErrors(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	cfgPath := filepath.Join(dir, "config.toml")
	t.Setenv("TOKENPULSE_CONFIG_PATH", cfgPath)
	cfg := config.Default()
	if err := config.NewWithPath(cfgPath).Save(&cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := usage.NewStore(filepath.Join(dir, "usage.db")).Open(); err != nil {
		t.Fatal(err)
	}

	err := run([]string{"--no-scan", "--date", "2026-11-25"})
	if err == nil {
		t.Fatal("expected error when --date is supplied without --raw, got nil")
	}
}
