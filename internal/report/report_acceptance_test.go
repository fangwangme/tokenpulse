package report

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

func TestAcceptanceCachedReportIsolatedFromMutation(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	service, _, path := newReport(t, now)
	store := usage.NewStore(path)
	msg := provider.NewMessage("antigravity", "gemini-3-8-flash", "google", "s1", "m1", now.UnixMilli(), provider.TokenBreakdown{Input: 100, Output: 50})
	msg.Date = "2026-11-25"
	msg.PricingDay = "2026-11-25"
	msg.ParserVersion = "antigravity-v9"
	if _, err := store.IngestMessages([]provider.UnifiedMessage{msg}, func(string, string, string, provider.TokenBreakdown) (float64, bool) {
		return 0.5, true
	}); err != nil {
		t.Fatal(err)
	}

	first, err := service.Report(Params{Preset: "today", Agents: []string{"antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Models) != 1 || len(first.Models[0].Agents) != 1 || first.Models[0].Agents[0] != "antigravity" {
		t.Fatalf("unexpected initial models: %+v", first.Models)
	}
	first.Models[0].Agents[0] = "agy"

	second, err := service.Report(Params{Preset: "today", Agents: []string{"antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if second.Models[0].Agents[0] != "antigravity" {
		t.Fatalf("cached report mutated by caller: got %q, want antigravity", second.Models[0].Agents[0])
	}
}

func TestAcceptanceOldSchemaReportsFriendlyErrorThenMigrates(t *testing.T) {
	dir := t.TempDir()
	seed := filepath.Join(dir, "seed.db")
	store := usage.NewStore(seed)
	if _, err := store.IngestMessages([]provider.UnifiedMessage{
		provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1",
			time.Now().UnixMilli(), provider.TokenBreakdown{Input: 100}),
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
	path := filepath.Join(dir, "usage.db")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := NewService(path).Report(Params{Preset: "today", Agents: []string{"claude"}}); !errors.Is(err, usage.ErrSchemaOutdated) {
		t.Fatalf("old schema error = %v, want ErrSchemaOutdated", err)
	}
	if err := usage.EnsureSchema(path); err != nil {
		t.Fatal(err)
	}
	if _, err := NewService(path).Report(Params{Preset: "today", Agents: []string{"claude"}}); err != nil {
		t.Fatal(err)
	}
}

func TestAcceptanceModelDetailRejectsExcessiveDateSpan(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	service, _, _ := newReport(t, now)

	detail, err := service.Model("claude-opus-4-6", "0001-01-01", "2026-11-25", []string{"claude"})
	if err == nil {
		t.Fatalf("expected error for excessive date span, got nil with %d perDay entries", len(detail.PerDay))
	}
}
