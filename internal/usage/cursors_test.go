package usage

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type recordingCursorStore struct {
	cursors map[string]FileCursor
	saves   int
}

func (s *recordingCursorStore) LoadFileCursors(string) (map[string]FileCursor, error) {
	return s.cursors, nil
}

func (s *recordingCursorStore) SaveFileCursors(cursors []FileCursor) error {
	s.saves++
	for _, cursor := range cursors {
		s.cursors[cursor.Path] = cursor
	}
	return nil
}

func TestParserCursorsCommitAfterParse(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".claude", "projects", "project")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "session.jsonl")
	content := `{"type":"assistant","requestId":"r1","session_id":"s1","timestamp":"2026-11-25T10:00:00Z","message":{"id":"m1","model":"claude-sonnet-4-5","usage":{"input_tokens":10,"output_tokens":5}}}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	store := &recordingCursorStore{cursors: map[string]FileCursor{}}
	parser := NewClaudeParser()
	parser.SetFileCursorStore(store)
	messages, err := parser.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1", len(messages))
	}
	if store.saves != 0 {
		t.Fatal("parser saved a cursor before ingestion")
	}
	CommitParserCursors(parser, store)
	if store.saves != 1 || len(store.cursors) != 1 {
		t.Fatalf("commit = saves %d cursors %d, want 1 and 1", store.saves, len(store.cursors))
	}

	since := time.Now().Add(-time.Hour)
	messages, err = parser.Parse(&since)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("unchanged file was parsed again: %d messages", len(messages))
	}
}
