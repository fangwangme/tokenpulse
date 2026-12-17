package usage

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

// Protects usage-sources.md "Antigravity": incremental parsing starts at local
// midnight, not UTC midnight.
func TestMidnightMillisUsesLocation(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	since := time.Date(2026, 11, 20, 0, 30, 0, 0, zone)
	want := time.Date(2026, 11, 20, 0, 0, 0, 0, zone).UnixMilli()
	if got := midnightMillis(since, zone); got != want {
		t.Fatalf("midnight = %d, want %d", got, want)
	}
	utcMidnight := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC).UnixMilli()
	if want == utcMidnight {
		t.Fatal("test zone must differ from UTC")
	}
}

// Protects usage-sources.md "Antigravity": Orca ACP conversation databases
// under ~/.config/orca/agy-sessions/*/conversations import as CLI sessions.
func TestAntigravityLocalConversationsIncludeOrcaSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sessionID := "11111111-2222-3333-4444-555555555555"
	requestUUID := "orca-request"
	responseID := "orca-response"
	dbPath := filepath.Join(home, ".config", "orca", "agy-sessions", "session-hash", "conversations", sessionID+".db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE trajectory_meta (trajectory_id TEXT);
CREATE TABLE steps (idx INTEGER PRIMARY KEY, metadata BLOB);
CREATE TABLE gen_metadata (idx INTEGER PRIMARY KEY, data BLOB);`); err != nil {
		t.Fatal(err)
	}
	stamp := append(protoTestVarintField(1, 1764540000), protoTestVarintField(2, 123000000)...)
	step := append(protoTestMessage(12, []byte(requestUUID)), protoTestMessage(1, stamp)...)
	usageFields := []byte{}
	usageFields = append(usageFields, protoTestVarintField(2, 100)...)
	usageFields = append(usageFields, protoTestVarintField(3, 50)...)
	usageFields = append(usageFields, protoTestVarintField(5, 5)...)
	usageFields = append(usageFields, protoTestVarintField(9, 10)...)
	usageFields = append(usageFields, protoTestVarintField(10, 40)...)
	usageFields = append(usageFields, protoTestMessage(11, []byte(responseID))...)
	payload := protoTestMessage(4, usageFields)
	payload = append(payload, protoTestMessage(19, []byte("gemini-4-hydrogen"))...)
	blob := append(protoTestMessage(1, payload), protoTestMessage(4, []byte(requestUUID))...)
	if _, err := db.Exec(`INSERT INTO trajectory_meta VALUES ('trajectory-orca')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO steps VALUES (0, ?)`, step); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO gen_metadata VALUES (0, ?)`, blob); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	parser := NewAntigravityParser(filepath.Join(t.TempDir(), "antigravity-cache"), nil)
	parser.SkipLanguageServers = true
	messages, err := parser.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %+v, want 1", messages)
	}
	message := messages[0]
	if message.SessionID != sessionID || message.ClientDetail != "antigravity-cli" || message.Client != "antigravity" {
		t.Fatalf("identity = %+v, want Orca session as antigravity-cli", message)
	}
	want := provider.TokenBreakdown{Input: 100, Output: 40, CacheRead: 5, Reasoning: 10}
	if message.Tokens != want {
		t.Fatalf("tokens = %+v, want %+v", message.Tokens, want)
	}
}
