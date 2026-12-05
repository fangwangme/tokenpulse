package usage

import (
	"database/sql"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

func TestAcceptanceDefaultSinceHonorsEarlierExplicitDate(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "usage.db"))
	now := time.Now().Local()
	msg := provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1", now.UnixMilli(), provider.TokenBreakdown{Input: 100})
	if _, err := store.IngestMessages([]provider.UnifiedMessage{msg}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordRefreshStarted("claude", now.UnixMilli()); err != nil {
		t.Fatal(err)
	}

	earlier := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local).AddDate(0, 0, -30)
	got, err := store.DefaultSince("claude", &earlier)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || !got.Equal(earlier) {
		t.Fatalf("DefaultSince with explicit earlier date = %v, want %v", got, earlier)
	}
}

func TestAcceptanceDefaultSinceIgnoresZeroRefreshStart(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "usage.db"))
	latest := time.Date(2026, 11, 25, 0, 0, 0, 0, time.Local)
	msg := provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1",
		latest.UnixMilli(), provider.TokenBreakdown{Input: 100})
	msg.Date = "2026-11-25"
	if _, err := store.IngestMessages([]provider.UnifiedMessage{msg}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordSourceAttempt("claude", latest.UnixMilli()); err != nil {
		t.Fatal(err)
	}
	got, err := store.DefaultSince("claude", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := latest.AddDate(0, 0, -fallbackLookbackDays)
	if got == nil || !got.Equal(want) {
		t.Fatalf("DefaultSince with zero refresh start = %v, want %v", got, want)
	}
}

func TestAcceptanceIngestRecomputesCostWhenTokensChange(t *testing.T) {
	store := NewStore(filepath.Join(t.TempDir(), "usage.db"))
	ts := time.Date(2026, 11, 25, 10, 0, 0, 0, time.Local).UnixMilli()
	costFn := func(canonical, providerID, date string, tokens provider.TokenBreakdown) (float64, bool) {
		return float64(tokens.Input+tokens.Output) * 10.0 / 1_000_000, true
	}

	first := provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1", ts, provider.TokenBreakdown{Input: 1000})
	if _, err := store.IngestMessages([]provider.UnifiedMessage{first}, costFn); err != nil {
		t.Fatal(err)
	}

	updated := provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1", ts, provider.TokenBreakdown{Input: 1000, Output: 1000})
	if _, err := store.IngestMessages([]provider.UnifiedMessage{updated}, costFn); err != nil {
		t.Fatal(err)
	}

	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var storedCost float64
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE source = 'claude' AND message_key = 'k1'").Scan(&storedCost); err != nil {
		t.Fatal(err)
	}
	if math.Abs(storedCost-0.02) > 1e-9 {
		t.Fatalf("stored cost after token increase = %f, want 0.02", storedCost)
	}

	higherRate := func(canonical, providerID, date string, tokens provider.TokenBreakdown) (float64, bool) {
		return float64(tokens.Input+tokens.Output) * 50.0 / 1_000_000, true
	}
	if _, err := store.IngestMessages([]provider.UnifiedMessage{updated}, higherRate); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE source = 'claude' AND message_key = 'k1'").Scan(&storedCost); err != nil {
		t.Fatal(err)
	}
	if math.Abs(storedCost-0.02) > 1e-9 {
		t.Fatalf("stored cost changed when tokens were unchanged = %f, want 0.02", storedCost)
	}
}

func TestAcceptanceCodexTotalOnlyCompactedStep(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	dir := filepath.Join(home, ".codex", "sessions", "2026", "11", "25")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"type":"session_meta","payload":{"id":"sess-compact","model":"gpt-5.2-codex","model_provider":"openai"}}
{"type":"event_msg","timestamp":"2026-11-25T10:00:00Z","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":500}}}}
`
	if err := os.WriteFile(filepath.Join(dir, "rollout-compact.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	messages, err := NewCodexParser().Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].TotalTokens() != 500 {
		t.Fatalf("codex total-only compacted step messages = %+v, want 1 message with total 500", messages)
	}
}

func TestAcceptanceOpenCodeScanErrorNotSwallowed(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "opencode.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE message (id TEXT, session_id TEXT, time_created INTEGER, data TEXT);
INSERT INTO message (id, session_id, time_created, data) VALUES (NULL, 's1', 1764064800000, '{"role":"assistant","modelID":"gpt-5","tokens":{"input":10,"output":5}}');`)
	db.Close()
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("OPENCODE_DB", dbPath)
	messages, err := NewOpenCodeParser().Parse(nil)
	if err == nil {
		t.Fatalf("expected scan error for NULL id row, got nil with %d messages (%+v)", len(messages), messages)
	}
}

func TestAcceptancePiMissingTimestampDeterministic(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".pi", "agent", "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := `{"type":"session","session_id":"pi-s1","model":"claude-sonnet-4-5","provider":"anthropic"}
{"type":"message","message":{"role":"assistant","usage":{"input":100,"output":50}}}
`
	if err := os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	parser := NewPiParser()
	first, err := parser.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	second, err := parser.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != len(second) {
		t.Fatalf("inconsistent message count: %d vs %d", len(first), len(second))
	}
	if len(first) > 0 && (first[0].MessageKey != second[0].MessageKey || first[0].Timestamp != second[0].Timestamp) {
		t.Fatalf("missing-timestamp Pi row drifted across parses: %+v vs %+v", first[0], second[0])
	}
}
