// Package report is the one reading of the usage ledger every surface shares.
package report

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fangwangme/tokenpulse/internal/modelid"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

const reportCacheEntries = 64
const maxReportSpanDays = 1826

// Agents are TokenPulse's names; the HTTP API maps antigravity to agy.
var AllAgents = []string{"claude", "codex", "copilot", "gemini", "opencode", "pi", "antigravity"}

type Totals struct {
	Cost       float64 `json:"cost"`
	Tokens     int64   `json:"tokens"`
	Input      int64   `json:"input"`
	Output     int64   `json:"output"`
	CacheRead  int64   `json:"cacheRead"`
	CacheWrite int64   `json:"cacheWrite"`
	Messages   int64   `json:"messages"`
	Sessions   int64   `json:"sessions"`
}

type CompanyTotals struct {
	Tokens int64   `json:"tokens"`
	Cost   float64 `json:"cost"`
}

type DaySummary struct {
	Totals
	Date      string                   `json:"date"`
	Companies map[string]CompanyTotals `json:"companies,omitempty"`
}

type ModelSummary struct {
	Totals
	Model    string   `json:"model"`
	Company  string   `json:"company"`
	Agents   []string `json:"agents"`
	LastUsed string   `json:"lastUsed"`
	Unpriced bool     `json:"unpriced"`
}

type Comparison struct {
	From         string `json:"from"`
	To           string `json:"to"`
	UntilMinutes *int   `json:"untilMinutes,omitempty"`
	Totals       Totals `json:"totals"`
}

type Range struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Report struct {
	Range           Range          `json:"range"`
	FirstDay        *string        `json:"firstDay"`
	ScannedAt       int64          `json:"scannedAt"`
	PricesAvailable bool           `json:"pricesAvailable"`
	Totals          Totals         `json:"totals"`
	Comparison      *Comparison    `json:"comparison"`
	Days            []DaySummary   `json:"days"`
	Models          []ModelSummary `json:"models"`
	Layout          string         `json:"layout"`
}

type AgentTotals struct {
	Agent string `json:"agent"`
	Totals
}

type DayModel struct {
	Model   string `json:"model"`
	Company string `json:"company"`
	Totals
}

type DayAgent struct {
	Agent  string     `json:"agent"`
	Totals Totals     `json:"totals"`
	Models []DayModel `json:"models"`
}

type DayDetail struct {
	Date   string     `json:"date"`
	Totals Totals     `json:"totals"`
	Agents []DayAgent `json:"agents"`
}

type ModelPerDay struct {
	Date   string  `json:"date"`
	Tokens int64   `json:"tokens"`
	Cost   float64 `json:"cost"`
}

type ModelDetail struct {
	Model    string        `json:"model"`
	Company  string        `json:"company"`
	Totals   Totals        `json:"totals"`
	LastUsed string        `json:"lastUsed"`
	Agents   []AgentTotals `json:"agents"`
	PerDay   []ModelPerDay `json:"perDay"`
}

// Params is a report request.
type Params struct {
	Preset   string
	From     string
	To       string
	Agents   []string
	DaysOnly bool
}

// Service answers reports from one ledger.
type Service struct {
	DBPath string
	Now    func() time.Time

	dbOnce          sync.Once
	dbMu            sync.Mutex
	db              *sql.DB
	dbErr           error
	mu              sync.Mutex
	generation      uint64
	cache           map[string]cacheEntry
	order           []string
	scanTime        int64
	scannedAtLoaded bool
	firstDays       map[string]*string
}

type cacheEntry struct {
	value any
}

func NewService(dbPath string) *Service {
	return &Service{
		DBPath: dbPath, Now: time.Now, cache: map[string]cacheEntry{}, firstDays: map[string]*string{},
	}
}

func (s *Service) open() (*sql.DB, error) {
	s.dbOnce.Do(func() {
		db, err := sql.Open("sqlite", "file:"+s.DBPath+"?mode=ro&_pragma=busy_timeout(5000)")
		if err == nil {
			db.SetMaxOpenConns(4)
			if schemaErr := usage.CheckReportSchema(db); schemaErr != nil {
				db.Close()
				db, err = nil, schemaErr
			}
		}
		s.dbMu.Lock()
		s.db, s.dbErr = db, err
		s.dbMu.Unlock()
	})
	s.dbMu.Lock()
	db, err := s.db, s.dbErr
	s.dbMu.Unlock()
	return db, err
}

// Close releases the shared read handle.
func (s *Service) Close() error {
	s.dbMu.Lock()
	db := s.db
	s.dbMu.Unlock()
	if db == nil {
		return nil
	}
	return db.Close()
}

// Clear drops every cached report; a scan, reprice or rebuild calls it.
func (s *Service) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	s.cache = map[string]cacheEntry{}
	s.order = nil
	s.scannedAtLoaded = false
	s.firstDays = map[string]*string{}
}

func (s *Service) cacheGet(key string) (any, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.cache[key]
	if !ok {
		return nil, false
	}
	for i, existing := range s.order {
		if existing == key {
			s.order = append(append(s.order[:i], s.order[i+1:]...), key)
			break
		}
	}
	return entry.value, true
}

func (s *Service) cachePut(key string, value any, generation uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation != generation {
		return
	}
	if _, ok := s.cache[key]; ok {
		s.cache[key] = cacheEntry{value}
		return
	}
	if len(s.order) >= reportCacheEntries {
		delete(s.cache, s.order[0])
		s.order = s.order[1:]
	}
	s.order = append(s.order, key)
	s.cache[key] = cacheEntry{value}
}

// metadata returns the in-memory scan time and first day, loading them once
// per invalidation so cache hits never open SQLite.
func (s *Service) metadata(agents []string) (int64, *string, uint64, error) {
	key := strings.Join(agents, ",")
	s.mu.Lock()
	if s.scannedAtLoaded {
		if first, ok := s.firstDays[key]; ok {
			scannedAt := s.scanTime
			generation := s.generation
			s.mu.Unlock()
			return scannedAt, first, generation, nil
		}
	}
	generation := s.generation
	s.mu.Unlock()
	db, err := s.open()
	if err != nil {
		return 0, nil, generation, err
	}
	scannedAt := s.scannedAtFrom(db)
	first := s.firstDay(db, agents)
	s.mu.Lock()
	if s.generation == generation {
		s.scanTime = scannedAt
		s.scannedAtLoaded = true
		s.firstDays[key] = first
	}
	s.mu.Unlock()
	return scannedAt, first, generation, nil
}

func (s *Service) scannedAtFrom(db *sql.DB) int64 {
	var value string
	if err := db.QueryRow("SELECT value FROM app_state WHERE key = 'scanned_at'").Scan(&value); err != nil {
		return 0
	}
	var ms int64
	_, _ = fmt.Sscan(value, &ms)
	return ms
}

// ScannedAtValue returns the recorded last-scan time.
func (s *Service) ScannedAtValue() (int64, error) {
	db, err := s.open()
	if err != nil {
		return 0, err
	}
	var value string
	if err := db.QueryRow("SELECT value FROM app_state WHERE key = 'scanned_at'").Scan(&value); err != nil {
		return 0, nil
	}
	var ms int64
	_, _ = fmt.Sscan(value, &ms)
	return ms, nil
}

// SetScannedAt records a completed scan.
func (s *Service) SetScannedAt(ms int64) error {
	db, err := sql.Open("sqlite", "file:"+s.DBPath+"?_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO app_state (key, value) VALUES ('scanned_at', ?)
ON CONFLICT(key) DO UPDATE SET value = excluded.value`, fmt.Sprintf("%d", ms))
	return err
}

func normalizeAgents(agents []string) ([]string, error) {
	if len(agents) == 0 {
		return nil, errors.New("no agents selected")
	}
	var out []string
	for _, agent := range agents {
		switch agent {
		case "claude", "codex", "copilot", "gemini", "opencode", "pi", "antigravity":
			out = append(out, agent)
		default:
			return nil, fmt.Errorf("unknown agent %q", agent)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (s *Service) firstDay(db *sql.DB, agents []string) *string {
	query := "SELECT MIN(date) FROM daily_model_usage WHERE 1=1"
	args := []any{}
	query, args = appendAgentFilter(query, args, agents)
	var value sql.NullString
	if err := db.QueryRow(query, args...).Scan(&value); err != nil || !value.Valid {
		return nil
	}
	return &value.String
}

func sourceFilter(agents []string) (string, []any) {
	if len(agents) == 0 {
		return "", nil
	}
	var parts []string
	var args []any
	for _, agent := range agents {
		if agent == "antigravity" {
			parts = append(parts, "source IN ('antigravity','antigravity-cli','antigravity-desktop','antigravity-ide')")
		} else {
			parts = append(parts, "source = ?")
			args = append(args, agent)
		}
	}
	return " AND (" + strings.Join(parts, " OR ") + ")", args
}

func appendAgentFilter(query string, args []any, agents []string) (string, []any) {
	filter, filterArgs := sourceFilter(agents)
	return query + filter, append(args, filterArgs...)
}

func parseDate(value string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", value, time.Local)
}

func formatDate(t time.Time) string { return t.Format("2006-01-02") }

func (s *Service) resolveRange(params Params, first *string) (time.Time, time.Time, error) {
	now := s.Now().In(time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var from, to time.Time
	switch params.Preset {
	case "", "today":
		from, to = today, today
	case "7d":
		from, to = today.AddDate(0, 0, -6), today
	case "30d":
		from, to = today.AddDate(0, 0, -29), today
	case "year":
		from, to = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.Local), today
	case "all":
		from, to = today, today
		if first != nil {
			if t, err := parseDate(*first); err == nil {
				from = t
			}
		}
	case "custom":
		var err error
		to = today
		from = today
		if params.To != "" {
			if to, err = parseDate(params.To); err != nil {
				return time.Time{}, time.Time{}, fmt.Errorf("invalid date %q", params.To)
			}
		}
		if params.From != "" {
			if from, err = parseDate(params.From); err != nil {
				return time.Time{}, time.Time{}, fmt.Errorf("invalid date %q", params.From)
			}
		}
		if from.After(to) {
			from, to = to, from
		}
		lower := today
		if first != nil {
			if t, err := parseDate(*first); err == nil {
				lower = t
			}
		}
		if from.Before(lower) || from.After(today) {
			return time.Time{}, time.Time{}, fmt.Errorf("from %s is outside %s..%s", formatDate(from), formatDate(lower), formatDate(today))
		}
		if to.Before(lower) || to.After(today) {
			return time.Time{}, time.Time{}, fmt.Errorf("to %s is outside %s..%s", formatDate(to), formatDate(lower), formatDate(today))
		}
	default:
		return time.Time{}, time.Time{}, fmt.Errorf("unknown preset %q", params.Preset)
	}
	return from, to, nil
}

// Report answers one report request.
func (s *Service) Report(params Params) (Report, error) {
	agents, err := normalizeAgents(params.Agents)
	if err != nil {
		return Report{}, err
	}
	scannedAt, first, generation, err := s.metadata(agents)
	if err != nil {
		return Report{}, err
	}
	from, to, err := s.resolveRange(params, first)
	if err != nil {
		return Report{}, err
	}
	key := fmt.Sprintf("%s|%s|%s|%s|%d|%s|%s|%t", params.Preset, params.From, params.To,
		strings.Join(agents, ","), scannedAt, formatDate(from), formatDate(to), params.DaysOnly)
	if formatDate(to) == s.Now().In(time.Local).Format("2006-01-02") {
		key += "|" + s.Now().In(time.Local).Format("15:04")
	}
	if cached, ok := s.cacheGet(key); ok {
		return cloneReport(cached.(Report)), nil
	}
	db, err := s.open()
	if err != nil {
		return Report{}, err
	}

	report := Report{
		Range:     Range{From: formatDate(from), To: formatDate(to)},
		FirstDay:  first,
		ScannedAt: scannedAt,
		Layout:    layoutFor(from, to),
		Models:    []ModelSummary{},
	}
	report.Days, err = daysFor(db, agents, from, to)
	if err != nil {
		return Report{}, err
	}
	if !params.DaysOnly {
		report.Totals, err = totalsFor(db, agents, from, to, nil)
		if err != nil {
			return Report{}, err
		}
		companiesByDay, err := dayCompaniesFor(db, agents, from, to)
		if err != nil {
			return Report{}, err
		}
		for i := range report.Days {
			if byCompany := companiesByDay[report.Days[i].Date]; len(byCompany) > 0 {
				report.Days[i].Companies = byCompany
			}
		}
		report.Models, err = modelsFor(db, agents, from, to)
		if err != nil {
			return Report{}, err
		}
		report.PricesAvailable = pricesAvailable(db)
		report.Comparison = comparisonFor(db, agents, from, to, first, s.Now(), params.Preset)
	}
	s.cachePut(key, report, generation)
	return cloneReport(report), nil
}

func cloneReport(report Report) Report {
	out := report
	if report.Comparison != nil {
		comparison := *report.Comparison
		out.Comparison = &comparison
	}
	out.Days = make([]DaySummary, len(report.Days))
	for i, day := range report.Days {
		out.Days[i] = day
		if day.Companies != nil {
			companies := make(map[string]CompanyTotals, len(day.Companies))
			for name, totals := range day.Companies {
				companies[name] = totals
			}
			out.Days[i].Companies = companies
		}
	}
	out.Models = make([]ModelSummary, len(report.Models))
	for i, model := range report.Models {
		out.Models[i] = model
		out.Models[i].Agents = append([]string(nil), model.Agents...)
	}
	return out
}

func pricesAvailable(db *sql.DB) bool {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM model_price_periods").Scan(&count); err == nil && count > 0 {
		return true
	}
	return false
}

func daysInclusive(from, to time.Time) int {
	return int(math.Round(to.Sub(from).Hours()/24)) + 1
}

func layoutFor(from, to time.Time) string {
	days := daysInclusive(from, to)
	if days <= 7 {
		return "strip"
	}
	fromMonday := mondayOf(from)
	toMonday := mondayOf(to)
	weeks := int(math.Round(toMonday.Sub(fromMonday).Hours()/24/7)) + 1
	if weeks <= 6 {
		return "week-rows"
	}
	return "week-columns"
}

func mondayOf(date time.Time) time.Time {
	offset := (int(date.Weekday()) + 6) % 7
	return date.AddDate(0, 0, -offset)
}

func totalsFor(db *sql.DB, agents []string, from, to time.Time, untilMinutes *int) (Totals, error) {
	if untilMinutes == nil {
		return rollupTotals(db, agents, from, to)
	}
	cutoff := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.Local).
		Add(time.Duration(*untilMinutes) * time.Minute).UnixMilli()
	query := `WITH filtered AS (
        SELECT date, ` + usage.CanonicalSourceSQL + ` AS source, session_id, message_key,
            input_tokens, output_tokens, cache_read_tokens, cache_write_tokens, total_tokens, cost_usd,
            rowid AS source_rowid,
            ` + usage.CanonicalSourceRankSQL + ` AS source_rank
        FROM usage_messages WHERE date >= ? AND date <= ? AND timestamp_ms <= ?`
	args := []any{formatDate(from), formatDate(to), cutoff}
	query, args = appendAgentFilter(query, args, agents)
	query += `), ranked AS (
        SELECT filtered.*, ROW_NUMBER() OVER (
            PARTITION BY source, message_key
            ORDER BY source_rank, total_tokens DESC, source_rowid DESC
        ) AS rn
        FROM filtered
    )
    SELECT COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0), COALESCE(SUM(input_tokens),0),
        COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0),
        COUNT(*), COUNT(DISTINCT source || '::' || session_id)
    FROM ranked WHERE source <> 'antigravity' OR rn = 1`
	var totals Totals
	err := db.QueryRow(query, args...).Scan(&totals.Cost, &totals.Tokens, &totals.Input, &totals.Output,
		&totals.CacheRead, &totals.CacheWrite, &totals.Messages, &totals.Sessions)
	return totals, err
}

func rollupTotals(db *sql.DB, agents []string, from, to time.Time) (Totals, error) {
	query := `SELECT COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0), COALESCE(SUM(input_tokens),0),
        COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0),
        COALESCE(SUM(message_count),0)
        FROM daily_model_usage WHERE date >= ? AND date <= ?`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	var totals Totals
	if err := db.QueryRow(query, args...).Scan(&totals.Cost, &totals.Tokens, &totals.Input, &totals.Output,
		&totals.CacheRead, &totals.CacheWrite, &totals.Messages); err != nil {
		return Totals{}, err
	}
	sessionQuery := `SELECT COUNT(DISTINCT ` + usage.CanonicalSourceSQL + ` || '::' || session_id)
        FROM daily_session_usage WHERE date >= ? AND date <= ?`
	sessionArgs := []any{formatDate(from), formatDate(to)}
	sessionQuery, sessionArgs = appendAgentFilter(sessionQuery, sessionArgs, agents)
	if err := db.QueryRow(sessionQuery, sessionArgs...).Scan(&totals.Sessions); err != nil {
		return Totals{}, err
	}
	return totals, nil
}

func daysFor(db *sql.DB, agents []string, from, to time.Time) ([]DaySummary, error) {
	query := `SELECT date, COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0), COALESCE(SUM(input_tokens),0),
        COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0),
        COALESCE(SUM(message_count),0)
        FROM daily_model_usage WHERE date >= ? AND date <= ?`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	query += " GROUP BY date ORDER BY date DESC"
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DaySummary{}
	index := map[string]int{}
	for rows.Next() {
		var day DaySummary
		if err := rows.Scan(&day.Date, &day.Cost, &day.Tokens, &day.Input, &day.Output, &day.CacheRead,
			&day.CacheWrite, &day.Messages); err != nil {
			return nil, err
		}
		index[day.Date] = len(out)
		out = append(out, day)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sessionQuery := `SELECT date, COUNT(DISTINCT ` + usage.CanonicalSourceSQL + ` || '::' || session_id)
        FROM daily_session_usage WHERE date >= ? AND date <= ?`
	sessionArgs := []any{formatDate(from), formatDate(to)}
	sessionQuery, sessionArgs = appendAgentFilter(sessionQuery, sessionArgs, agents)
	sessionQuery += " GROUP BY date"
	sessionRows, err := db.Query(sessionQuery, sessionArgs...)
	if err != nil {
		return nil, err
	}
	defer sessionRows.Close()
	for sessionRows.Next() {
		var date string
		var sessions int64
		if err := sessionRows.Scan(&date, &sessions); err != nil {
			return nil, err
		}
		if i, ok := index[date]; ok {
			out[i].Sessions = sessions
		}
	}
	return out, sessionRows.Err()
}

func dayCompaniesFor(db *sql.DB, agents []string, from, to time.Time) (map[string]map[string]CompanyTotals, error) {
	query := `SELECT date, model_id, COALESCE(SUM(total_tokens),0), COALESCE(SUM(cost_usd),0)
        FROM daily_model_usage WHERE date >= ? AND date <= ?`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	query += " GROUP BY date, model_id"
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]CompanyTotals{}
	for rows.Next() {
		var date, model string
		var tokens int64
		var cost float64
		if err := rows.Scan(&date, &model, &tokens, &cost); err != nil {
			return nil, err
		}
		company := modelid.DetectProviderFromModel(model)
		if company != "anthropic" && company != "openai" && company != "google" {
			company = "other"
		}
		if out[date] == nil {
			out[date] = map[string]CompanyTotals{}
		}
		cur := out[date][company]
		cur.Tokens += tokens
		cur.Cost += cost
		out[date][company] = cur
	}
	return out, rows.Err()
}

func modelsFor(db *sql.DB, agents []string, from, to time.Time) ([]ModelSummary, error) {
	query := `SELECT model_id, COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0),
        COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0),
        COALESCE(SUM(cache_write_tokens),0), COALESCE(SUM(message_count),0), MAX(date),
        GROUP_CONCAT(DISTINCT source)
        FROM daily_model_usage WHERE date >= ? AND date <= ?`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	query += " GROUP BY model_id ORDER BY SUM(total_tokens) DESC, model_id ASC"
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelSummary{}
	index := map[string]int{}
	for rows.Next() {
		var model ModelSummary
		var agentList string
		if err := rows.Scan(&model.Model, &model.Cost, &model.Tokens, &model.Input, &model.Output,
			&model.CacheRead, &model.CacheWrite, &model.Messages, &model.LastUsed, &agentList); err != nil {
			return nil, err
		}
		model.Company = modelid.DetectProviderFromModel(model.Model)
		model.Agents = splitAgents(agentList)
		index[model.Model] = len(out)
		out = append(out, model)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := fillModelSessions(db, agents, from, to, out, index); err != nil {
		return nil, err
	}
	if err := fillModelUnpriced(db, agents, from, to, out, index); err != nil {
		return nil, err
	}
	return out, nil
}

func fillModelSessions(db *sql.DB, agents []string, from, to time.Time, models []ModelSummary, index map[string]int) error {
	query := `SELECT model_id, COUNT(DISTINCT ` + usage.CanonicalSourceSQL + ` || '::' || session_id)
        FROM daily_session_usage WHERE date >= ? AND date <= ?`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	query += " GROUP BY model_id"
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var model string
		var sessions int64
		if err := rows.Scan(&model, &sessions); err != nil {
			return err
		}
		if i, ok := index[model]; ok {
			models[i].Sessions = sessions
		}
	}
	return rows.Err()
}

func fillModelUnpriced(db *sql.DB, agents []string, from, to time.Time, models []ModelSummary, index map[string]int) error {
	query := `SELECT DISTINCT canonical_model_id FROM usage_messages
        WHERE date >= ? AND date <= ? AND unpriced = 1`
	args := []any{formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	rows, err := db.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var model string
		if err := rows.Scan(&model); err != nil {
			return err
		}
		if i, ok := index[model]; ok {
			models[i].Unpriced = true
		}
	}
	return rows.Err()
}

func splitAgents(value string) []string {
	if value == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, agent := range strings.Split(value, ",") {
		agent = strings.TrimSpace(agent)
		if agent == "" || seen[agent] {
			continue
		}
		seen[agent] = true
		out = append(out, agent)
	}
	sort.Strings(out)
	return out
}

func comparisonFor(db *sql.DB, agents []string, from, to time.Time, first *string, now time.Time, preset string) *Comparison {
	if preset == "year" || preset == "all" {
		return nil
	}
	days := daysInclusive(from, to)
	if days == 1 {
		weekday := from
		previous := weekday.AddDate(0, 0, -7)
		if first != nil {
			if firstDate, err := parseDate(*first); err == nil && previous.Before(firstDate) {
				return nil
			}
		}
		comparison := &Comparison{From: formatDate(previous), To: formatDate(previous)}
		var until *int
		if formatDate(from) == now.In(time.Local).Format("2006-01-02") {
			minutes := now.In(time.Local).Hour()*60 + now.In(time.Local).Minute()
			until = &minutes
			comparison.UntilMinutes = until
		}
		totals, err := totalsFor(db, agents, previous, previous, until)
		if err != nil {
			return nil
		}
		comparison.Totals = totals
		return comparison
	}
	previousTo := from.AddDate(0, 0, -1)
	previousFrom := previousTo.AddDate(0, 0, -(days - 1))
	if first != nil {
		if firstDate, err := parseDate(*first); err == nil && previousFrom.Before(firstDate) {
			return nil
		}
	}
	comparison := &Comparison{From: formatDate(previousFrom), To: formatDate(previousTo)}
	totals, err := totalsFor(db, agents, previousFrom, previousTo, nil)
	if err != nil {
		return nil
	}
	comparison.Totals = totals
	return comparison
}

// Day answers one day's detail.
func (s *Service) Day(date string, agents []string) (DayDetail, error) {
	agents, err := normalizeAgents(agents)
	if err != nil {
		return DayDetail{}, err
	}
	day, err := parseDate(date)
	if err != nil {
		return DayDetail{}, fmt.Errorf("invalid date %q", date)
	}
	db, err := s.open()
	if err != nil {
		return DayDetail{}, err
	}
	detail := DayDetail{Date: date, Agents: []DayAgent{}}
	detail.Totals, err = rollupTotals(db, agents, day, day)
	if err != nil {
		return DayDetail{}, err
	}
	query := `SELECT ` + usage.CanonicalSourceSQL + ` AS agent, model_id,
        COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0), COALESCE(SUM(input_tokens),0),
        COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0),
        COALESCE(SUM(message_count),0)
        FROM daily_model_usage WHERE date = ?`
	args := []any{date}
	query, args = appendAgentFilter(query, args, agents)
	query += " GROUP BY agent, model_id ORDER BY SUM(total_tokens) DESC"
	rows, err := db.Query(query, args...)
	if err != nil {
		return DayDetail{}, err
	}
	defer rows.Close()
	agentIndex := map[string]int{}
	for rows.Next() {
		var agent, model string
		var totals Totals
		if err := rows.Scan(&agent, &model, &totals.Cost, &totals.Tokens, &totals.Input, &totals.Output,
			&totals.CacheRead, &totals.CacheWrite, &totals.Messages); err != nil {
			return DayDetail{}, err
		}
		index, ok := agentIndex[agent]
		if !ok {
			index = len(detail.Agents)
			agentIndex[agent] = index
			detail.Agents = append(detail.Agents, DayAgent{Agent: agent, Models: []DayModel{}})
		}
		detail.Agents[index].Totals.Cost += totals.Cost
		detail.Agents[index].Totals.Tokens += totals.Tokens
		detail.Agents[index].Totals.Input += totals.Input
		detail.Agents[index].Totals.Output += totals.Output
		detail.Agents[index].Totals.CacheRead += totals.CacheRead
		detail.Agents[index].Totals.CacheWrite += totals.CacheWrite
		detail.Agents[index].Totals.Messages += totals.Messages
		detail.Agents[index].Models = append(detail.Agents[index].Models, DayModel{
			Model: model, Company: modelid.DetectProviderFromModel(model), Totals: totals,
		})
	}
	if err := rows.Err(); err != nil {
		return DayDetail{}, err
	}
	agentSessions := map[string]map[string]bool{}
	modelSessions := map[[2]string]map[string]bool{}
	sessionQuery := `SELECT ` + usage.CanonicalSourceSQL + ` AS agent, model_id, session_id
        FROM daily_session_usage WHERE date = ?`
	sessionArgs := []any{date}
	sessionQuery, sessionArgs = appendAgentFilter(sessionQuery, sessionArgs, agents)
	sessionRows, err := db.Query(sessionQuery, sessionArgs...)
	if err != nil {
		return DayDetail{}, err
	}
	for sessionRows.Next() {
		var agent, model, session string
		if err := sessionRows.Scan(&agent, &model, &session); err != nil {
			sessionRows.Close()
			return DayDetail{}, err
		}
		if agentSessions[agent] == nil {
			agentSessions[agent] = map[string]bool{}
		}
		agentSessions[agent][session] = true
		key := [2]string{agent, model}
		if modelSessions[key] == nil {
			modelSessions[key] = map[string]bool{}
		}
		modelSessions[key][session] = true
	}
	if err := sessionRows.Err(); err != nil {
		sessionRows.Close()
		return DayDetail{}, err
	}
	sessionRows.Close()
	for agent, index := range agentIndex {
		detail.Agents[index].Totals.Sessions = int64(len(agentSessions[agent]))
		for i := range detail.Agents[index].Models {
			key := [2]string{agent, detail.Agents[index].Models[i].Model}
			detail.Agents[index].Models[i].Totals.Sessions = int64(len(modelSessions[key]))
		}
	}
	sort.SliceStable(detail.Agents, func(i, j int) bool { return detail.Agents[i].Totals.Tokens > detail.Agents[j].Totals.Tokens })
	return detail, nil
}

// Model answers one model's detail over a range, with per-day zero fill.
func (s *Service) Model(model, from, to string, agents []string) (ModelDetail, error) {
	agents, err := normalizeAgents(agents)
	if err != nil {
		return ModelDetail{}, err
	}
	fromDate, err := parseDate(from)
	if err != nil {
		return ModelDetail{}, fmt.Errorf("invalid date %q", from)
	}
	toDate, err := parseDate(to)
	if err != nil {
		return ModelDetail{}, fmt.Errorf("invalid date %q", to)
	}
	if fromDate.After(toDate) {
		fromDate, toDate = toDate, fromDate
	}
	if daysInclusive(fromDate, toDate) > maxReportSpanDays {
		return ModelDetail{}, fmt.Errorf("date span exceeds %d days", maxReportSpanDays)
	}
	canonical := modelid.Canonical(model)
	db, err := s.open()
	if err != nil {
		return ModelDetail{}, err
	}
	detail := ModelDetail{
		Model: canonical, Company: modelid.DetectProviderFromModel(canonical),
		Agents: []AgentTotals{}, PerDay: []ModelPerDay{},
	}
	detail.Totals, err = totalsForModel(db, agents, canonical, fromDate, toDate)
	if err != nil {
		return ModelDetail{}, err
	}
	query := `SELECT MAX(date) FROM daily_model_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	args := []any{canonical, formatDate(fromDate), formatDate(toDate)}
	query, args = appendAgentFilter(query, args, agents)
	_ = db.QueryRow(query, args...).Scan(&detail.LastUsed)

	agentQuery := `SELECT ` + usage.CanonicalSourceSQL + `, COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0),
        COALESCE(SUM(input_tokens),0), COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0),
        COALESCE(SUM(cache_write_tokens),0), COALESCE(SUM(message_count),0)
        FROM daily_model_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	agentArgs := []any{canonical, formatDate(fromDate), formatDate(toDate)}
	agentQuery, agentArgs = appendAgentFilter(agentQuery, agentArgs, agents)
	agentQuery += " GROUP BY 1 ORDER BY SUM(total_tokens) DESC"
	rows, err := db.Query(agentQuery, agentArgs...)
	if err != nil {
		return ModelDetail{}, err
	}
	for rows.Next() {
		var entry AgentTotals
		if err := rows.Scan(&entry.Agent, &entry.Cost, &entry.Tokens, &entry.Input, &entry.Output,
			&entry.CacheRead, &entry.CacheWrite, &entry.Messages); err != nil {
			rows.Close()
			return ModelDetail{}, err
		}
		detail.Agents = append(detail.Agents, entry)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return ModelDetail{}, err
	}
	rows.Close()

	sessionQuery := `SELECT ` + usage.CanonicalSourceSQL + `, COUNT(DISTINCT session_id)
        FROM daily_session_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	sessionArgs := []any{canonical, formatDate(fromDate), formatDate(toDate)}
	sessionQuery, sessionArgs = appendAgentFilter(sessionQuery, sessionArgs, agents)
	sessionQuery += " GROUP BY 1"
	sessionRows, err := db.Query(sessionQuery, sessionArgs...)
	if err != nil {
		return ModelDetail{}, err
	}
	sessions := map[string]int64{}
	for sessionRows.Next() {
		var agent string
		var count int64
		if err := sessionRows.Scan(&agent, &count); err != nil {
			sessionRows.Close()
			return ModelDetail{}, err
		}
		sessions[agent] = count
	}
	if err := sessionRows.Err(); err != nil {
		sessionRows.Close()
		return ModelDetail{}, err
	}
	sessionRows.Close()
	for i := range detail.Agents {
		detail.Agents[i].Sessions = sessions[detail.Agents[i].Agent]
	}

	perDay := map[string]ModelPerDay{}
	dayQuery := `SELECT date, COALESCE(SUM(total_tokens),0), COALESCE(SUM(cost_usd),0)
        FROM daily_model_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	dayArgs := []any{canonical, formatDate(fromDate), formatDate(toDate)}
	dayQuery, dayArgs = appendAgentFilter(dayQuery, dayArgs, agents)
	dayQuery += " GROUP BY date"
	dayRows, err := db.Query(dayQuery, dayArgs...)
	if err != nil {
		return ModelDetail{}, err
	}
	for dayRows.Next() {
		var entry ModelPerDay
		if err := dayRows.Scan(&entry.Date, &entry.Tokens, &entry.Cost); err != nil {
			dayRows.Close()
			return ModelDetail{}, err
		}
		perDay[entry.Date] = entry
	}
	if err := dayRows.Err(); err != nil {
		dayRows.Close()
		return ModelDetail{}, err
	}
	dayRows.Close()
	for date := fromDate; !date.After(toDate); date = date.AddDate(0, 0, 1) {
		key := formatDate(date)
		entry, ok := perDay[key]
		if !ok {
			entry = ModelPerDay{Date: key}
		}
		detail.PerDay = append(detail.PerDay, entry)
	}
	return detail, nil
}

func totalsForModel(db *sql.DB, agents []string, model string, from, to time.Time) (Totals, error) {
	query := `SELECT COALESCE(SUM(cost_usd),0), COALESCE(SUM(total_tokens),0), COALESCE(SUM(input_tokens),0),
        COALESCE(SUM(output_tokens),0), COALESCE(SUM(cache_read_tokens),0), COALESCE(SUM(cache_write_tokens),0),
        COALESCE(SUM(message_count),0)
        FROM daily_model_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	args := []any{model, formatDate(from), formatDate(to)}
	query, args = appendAgentFilter(query, args, agents)
	var totals Totals
	if err := db.QueryRow(query, args...).Scan(&totals.Cost, &totals.Tokens, &totals.Input, &totals.Output,
		&totals.CacheRead, &totals.CacheWrite, &totals.Messages); err != nil {
		return Totals{}, err
	}
	sessionQuery := `SELECT COUNT(DISTINCT ` + usage.CanonicalSourceSQL + ` || '::' || session_id)
        FROM daily_session_usage WHERE model_id = ? AND date >= ? AND date <= ?`
	sessionArgs := []any{model, formatDate(from), formatDate(to)}
	sessionQuery, sessionArgs = appendAgentFilter(sessionQuery, sessionArgs, agents)
	err := db.QueryRow(sessionQuery, sessionArgs...).Scan(&totals.Sessions)
	return totals, err
}
