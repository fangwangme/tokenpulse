package usage

import (
	"testing"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

// Protects usage-report.md "By model": legacy Antigravity sources collapse to
// one agent and a message key duplicated across clients counts once.
func TestLoadModelSummariesDeduplicatesAntigravity(t *testing.T) {
	store := NewStore(t.TempDir() + "/usage.db")
	stamp := int64(1764000000000)
	build := func(source string, input int64) provider.UnifiedMessage {
		return provider.NewMessage(source, "gemini-3-pro", "google", "session", "same-key", stamp,
			provider.TokenBreakdown{Input: input})
	}
	cost := func(string, string, string, provider.TokenBreakdown) (float64, bool) { return 0, false }
	if _, err := store.IngestMessages([]provider.UnifiedMessage{
		build("antigravity", 10), build("antigravity-cli", 5),
	}, cost); err != nil {
		t.Fatal(err)
	}
	rows, err := store.LoadModelSummaries(nil, nil, []string{"antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	row := rows[0]
	if row.Tokens != 10 || row.MessageCount != 1 || len(row.Sessions) != 1 || !row.Sources["antigravity"] {
		t.Fatalf("row = %+v", row)
	}
}

func TestCanonicalAntigravityWinsWhileRawSourcesRemain(t *testing.T) {
	store := NewStore(t.TempDir() + "/usage.db")
	stamp := int64(1764000000000)
	build := func(source string, input int64) provider.UnifiedMessage {
		return provider.NewMessage(source, "gemini-3-pro", "google", "session", "same-key", stamp,
			provider.TokenBreakdown{Input: input})
	}
	cost := func(string, string, string, provider.TokenBreakdown) (float64, bool) { return 0, false }
	messages := []provider.UnifiedMessage{build("antigravity", 5), build("antigravity-cli", 10)}
	if _, err := store.IngestMessages(messages, cost); err != nil {
		t.Fatal(err)
	}

	models, err := store.LoadModelSummaries(nil, nil, []string{"antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].Tokens != 5 || models[0].MessageCount != 1 {
		t.Fatalf("model summary = %+v", models)
	}
	daily, err := store.LoadDailyRows(nil, nil, []string{"antigravity"})
	if err != nil {
		t.Fatal(err)
	}
	if len(daily) != 1 || daily[0].TotalTokens != 5 || daily[0].MessageCount != 1 {
		t.Fatalf("daily summary = %+v", daily)
	}
	rawModels, err := store.LoadRawModelsForDate(messages[0].Date)
	if err != nil {
		t.Fatal(err)
	}
	if len(rawModels) != 1 || rawModels[0].TotalTokens != 5 || rawModels[0].MessageCount != 1 {
		t.Fatalf("raw models = %+v", rawModels)
	}

	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var rawRows int
	if err := db.QueryRow("SELECT COUNT(*) FROM usage_messages").Scan(&rawRows); err != nil {
		t.Fatal(err)
	}
	if rawRows != 2 {
		t.Fatalf("raw rows = %d, want both source rows kept", rawRows)
	}
}

func TestSourceHealthCanonicalizesLegacyKeys(t *testing.T) {
	store := NewStore(t.TempDir() + "/usage.db")
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO source_refresh_state
        (source, last_refresh_started_ms, last_attempt_at, last_success_at, error)
        VALUES ('antigravity-cli', 100, 200, 300, 'legacy error'),
               ('antigravity', 400, 500, 600, '')`); err != nil {
		t.Fatal(err)
	}
	health, err := store.SourceHealth()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := health["antigravity"]
	if !ok || len(health) != 1 {
		t.Fatalf("health = %+v", health)
	}
	if entry.LastAttemptAt != 500 || entry.LastSuccessAt != 600 || entry.Error != "" {
		t.Fatalf("merged health = %+v", entry)
	}
	started, err := store.lastRefreshStartedMs("antigravity")
	if err != nil {
		t.Fatal(err)
	}
	if started == nil || *started != 400 {
		t.Fatalf("lastRefreshStartedMs = %v", started)
	}
}
