package usage

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

// GeminiParser reads Gemini CLI session files (legacy JSON and streamed JSONL).
type GeminiParser struct {
	cursors FileCursorStore
}

const geminiParserVersion = "gemini-v3"

func NewGeminiParser() *GeminiParser { return &GeminiParser{} }

func (p *GeminiParser) SetFileCursorStore(store FileCursorStore) { p.cursors = store }

func (p *GeminiParser) Name() string                     { return "gemini" }
func (p *GeminiParser) ParserVersion() string            { return geminiParserVersion }
func (p *GeminiParser) IncrementalMode() IncrementalMode { return ReplaceChangedSessions }

func (p *GeminiParser) SessionPaths() []string {
	home, _ := os.UserHomeDir()
	return []string{filepath.Join(home, ".gemini", "tmp")}
}

// GeminiTokens is the token object of one Gemini message.
type GeminiTokens struct {
	Input    *int64 `json:"input"`
	Output   *int64 `json:"output"`
	Cached   *int64 `json:"cached"`
	Thoughts *int64 `json:"thoughts"`
	Tool     *int64 `json:"tool"`
	Total    *int64 `json:"total"`
}

func (t GeminiTokens) Breakdown() provider.TokenBreakdown {
	input := max(deref(t.Input), 0)
	output := max(deref(t.Output), 0)
	cacheRead := max(deref(t.Cached), 0)
	reasoning := max(deref(t.Thoughts), 0)
	tool := max(deref(t.Tool), 0)
	total := max(deref(t.Total), 0)
	if total > 0 && total == input+output+reasoning+tool {
		input -= cacheRead
		if input < 0 {
			input = 0
		}
	}
	known := input + output + cacheRead + reasoning + tool
	remaining := total - known
	if remaining < 0 {
		remaining = 0
	}
	return provider.TokenBreakdown{
		Input: input + tool + remaining, Output: output, CacheRead: cacheRead, Reasoning: reasoning,
	}
}

func (p *GeminiParser) Parse(since *time.Time) ([]provider.UnifiedMessage, error) {
	var all []provider.UnifiedMessage
	for _, root := range p.SessionPaths() {
		files := DiscoverFiles(root, []string{"json", "jsonl"}, since)
		filtered := files[:0]
		for _, file := range files {
			name := filepath.Base(file)
			if strings.HasPrefix(name, "session-") || strings.HasSuffix(name, ".jsonl") {
				filtered = append(filtered, file)
			}
		}
		var cursors []FileCursor
		if since != nil {
			filtered, cursors = FilterChangedFiles(p.cursors, geminiParserVersion, filtered)
		} else {
			cursors = FileCursorsFor(filtered, geminiParserVersion)
		}
		all = append(all, ParseFilesParallel(filtered, p.parseFile)...)
		SaveParsedFileCursors(p.cursors, cursors)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Timestamp < all[j].Timestamp })
	return all, nil
}

func (p *GeminiParser) parseFile(path string) []provider.UnifiedMessage {
	if strings.HasSuffix(path, ".jsonl") {
		return p.parseJSONL(path)
	}
	return p.parseJSON(path)
}

type geminiSession struct {
	SessionID   string          `json:"sessionId"`
	StartTime   string          `json:"startTime"`
	LastUpdated string          `json:"lastUpdated"`
	Messages    []geminiMessage `json:"messages"`
}

type geminiMessage struct {
	ID        string        `json:"id"`
	Timestamp string        `json:"timestamp"`
	Type      string        `json:"type"`
	Model     string        `json:"model"`
	Tokens    *GeminiTokens `json:"tokens"`
}

func (p *GeminiParser) parseJSON(path string) []provider.UnifiedMessage {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var session geminiSession
	if err := json.Unmarshal(content, &session); err != nil {
		return nil
	}
	sessionID := session.SessionID
	if sessionID == "" {
		sessionID = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	var messages []provider.UnifiedMessage
	for index, message := range session.Messages {
		if message.Type != "gemini" || message.Tokens == nil || message.Model == "" {
			continue
		}
		timestamp := int64(0)
		if ts, ok := parseRFC3339Millis(message.Timestamp); ok {
			timestamp = ts
		} else if ts, ok := parseRFC3339Millis(session.LastUpdated); ok {
			timestamp = ts
		} else if ts, ok := parseRFC3339Millis(session.StartTime); ok {
			timestamp = ts
		}
		tokens := message.Tokens.Breakdown()
		if tokens.IsEmpty() {
			continue
		}
		key := message.ID
		if key == "" {
			key = sessionID + ":" + itoaInt(index) + ":" + message.Model + ":" + strconvI64(deref(message.Tokens.Input))
		}
		msg := provider.NewMessage("gemini", message.Model, "google", sessionID, key, timestamp, tokens)
		msg.ParserVersion = geminiParserVersion
		messages = append(messages, msg)
	}
	return messages
}

func (p *GeminiParser) parseJSONL(path string) []provider.UnifiedMessage {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	sessionID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var lastUpdated, startTime int64
	var messages []provider.UnifiedMessage
	positions := map[string]int{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	index := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		idx := index
		index++
		if line == "" {
			continue
		}
		var entry struct {
			SessionID   string        `json:"sessionId"`
			StartTime   string        `json:"startTime"`
			LastUpdated string        `json:"lastUpdated"`
			ID          string        `json:"id"`
			Timestamp   string        `json:"timestamp"`
			Type        string        `json:"type"`
			Model       string        `json:"model"`
			Tokens      *GeminiTokens `json:"tokens"`
		}
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		if entry.SessionID != "" {
			sessionID = entry.SessionID
		}
		if ts, ok := parseRFC3339Millis(entry.LastUpdated); ok {
			lastUpdated = ts
		}
		if ts, ok := parseRFC3339Millis(entry.StartTime); ok {
			startTime = ts
		}
		if entry.Type != "gemini" || entry.Model == "" || entry.Tokens == nil {
			continue
		}
		timestamp := lastUpdated
		if timestamp == 0 {
			timestamp = startTime
		}
		if ts, ok := parseRFC3339Millis(entry.Timestamp); ok {
			timestamp = ts
		}
		key := entry.ID
		if key == "" {
			key = sessionID + ":" + itoaInt(idx) + ":" + entry.Model + ":" + strconvI64(deref(entry.Tokens.Input))
		}
		tokens := entry.Tokens.Breakdown()
		if tokens.IsEmpty() {
			continue
		}
		msg := provider.NewMessage("gemini", entry.Model, "google", sessionID, key, timestamp, tokens)
		msg.ParserVersion = geminiParserVersion
		if pos, ok := positions[key]; ok {
			messages[pos] = msg
		} else {
			positions[key] = len(messages)
			messages = append(messages, msg)
		}
	}
	return messages
}
