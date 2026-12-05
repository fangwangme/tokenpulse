package tui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/fangwangme/tokenpulse/internal/config"
	"github.com/fangwangme/tokenpulse/internal/keeper"
	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/remote"
	"github.com/fangwangme/tokenpulse/internal/report"
	rt "github.com/fangwangme/tokenpulse/internal/runtime"
	"github.com/fangwangme/tokenpulse/internal/scan"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

// Protects tui-usage.md "Quota": out-of-range provider percentages cannot
// produce a negative or oversized bar.
func TestGaugeFillClamps(t *testing.T) {
	cases := map[float64]int{-50: 0, 0: 0, 50: 10, 100: 20, 150: 20}
	for percent, want := range cases {
		if got := gaugeFill(percent, 20); got != want {
			t.Errorf("gaugeFill(%v, 20) = %d, want %d", percent, got, want)
		}
	}
}

// Protects tui-usage.md "Model detail": the sparkline writes whole runes and
// maps the largest day to the tallest level.
func TestSparklineUsesWholeRunes(t *testing.T) {
	for _, test := range []struct {
		values []int64
		want   string
	}{{[]int64{0}, "▁"}, {[]int64{10}, "█"}, {[]int64{5, 10}, "▅█"}} {
		got := sparklineText(test.values)
		if got != test.want {
			t.Errorf("sparklineText(%v) = %q, want %q", test.values, got, test.want)
		}
		if utf8.RuneCountInString(got) != len(test.values) {
			t.Errorf("sparklineText(%v) has %d runes, want %d", test.values, utf8.RuneCountInString(got), len(test.values))
		}
	}
}

func TestTruncateHandlesNonPositiveWidth(t *testing.T) {
	if got := truncate("hello", -1); got != "" {
		t.Fatalf("truncate(-1) = %q, want empty", got)
	}
	if got := truncate("hello", 0); got != "" {
		t.Fatalf("truncate(0) = %q, want empty", got)
	}
	if got := truncate("hello", 1); got != "h" {
		t.Fatalf("truncate(1) = %q, want h", got)
	}
}

func TestRenderQuotaIncludesPaceAndReset(t *testing.T) {
	cfg := config.Default()
	resets := time.Now().Add(2*time.Hour + 15*time.Minute)
	periodMs := int64(5 * 3600 * 1000)
	m := &model{
		opts: Options{Config: cfg},
		snapshots: []provider.QuotaSnapshot{{
			Provider: "claude",
			Windows: []provider.RateWindow{{
				ID:          "session",
				Label:       "Session (5h)",
				UsedPercent: 80,
				PeriodMs:    &periodMs,
				ResetsAt:    &resets,
			}},
		}},
	}
	out := m.renderQuota(100)
	if !strings.Contains(out, "pace") || !strings.Contains(out, "reset") {
		t.Fatalf("renderQuota missing pace or reset:\n%s", out)
	}
}

func TestApplyQuotaViewHidesDisabledProviders(t *testing.T) {
	m := &model{}
	m.applyQuotaView(rt.QuotaView{Providers: []rt.QuotaProviderView{
		{Provider: "claude", Enabled: true, Snapshot: &provider.QuotaSnapshot{Provider: "claude"}},
		{Provider: "opencode", Enabled: false, Snapshot: &provider.QuotaSnapshot{Provider: "opencode"}},
	}})
	if len(m.snapshots) != 1 || m.snapshots[0].Provider != "claude" {
		t.Fatalf("snapshots = %+v", m.snapshots)
	}
}

func TestApplyQuotaViewShowsEmptyProvidersWhenEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.Display.ShowEmptyProviders = true
	m := &model{opts: Options{Config: cfg}}
	m.applyQuotaView(rt.QuotaView{Providers: []rt.QuotaProviderView{{Provider: "opencode", Enabled: true}}})
	if len(m.snapshots) != 1 || m.snapshots[0].Provider != "opencode" || len(m.snapshots[0].Windows) != 0 {
		t.Fatalf("snapshots = %+v", m.snapshots)
	}
}

func TestRenderSettingsIncludesWebRemote(t *testing.T) {
	cfg := config.Default()
	m := &model{opts: Options{Config: cfg}}
	out := m.renderSettings(100)
	if !strings.Contains(out, "Web remote") {
		t.Fatalf("renderSettings omitted Web remote row:\n%s", out)
	}
}

func TestInProcessAttachExposesLocalSocketForSecondClient(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_ENV", "test")
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	t.Setenv("TOKENPULSE_CONFIG_PATH", filepath.Join(dir, "config.toml"))

	manager, err := config.New()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := manager.Load()
	if err != nil {
		t.Fatal(err)
	}
	scanner, err := scan.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	opts := Options{DataDir: dir, Scanner: scanner, Config: cfg, ConfigManager: manager, NoScan: true}
	first, err := attachClient(opts)
	if err != nil {
		t.Fatalf("first attachClient: %v", err)
	}
	defer first.Close()
	if first.IsRemote() {
		t.Fatal("first attachClient should be in-process")
	}

	// Second TUI attaches over the in-process Unix socket.
	second, err := attachClient(opts)
	if err != nil {
		t.Fatalf("second attachClient: %v", err)
	}
	defer second.Close()
	if !second.IsRemote() {
		t.Fatal("second attachClient should attach as SocketClient")
	}
	if _, err := remote.NewLocalClient(dir).Status(); err != nil {
		t.Fatalf("local socket status: %v", err)
	}

	// Shutdown over the in-process socket must be refused (403) so the second
	// TUI cannot stop the first TUI's runtime.
	if err := remote.NewLocalClient(dir).Shutdown(); err == nil {
		t.Fatal("in-process local socket allowed /api/shutdown")
	}

	// Second TUI's Web remote toggle must not stop the first TUI, and its
	// header/settings must show attached-local state rather than web ON.
	m2 := newModel(opts, second)
	if cmd := m2.toggleWebRemote(); cmd != nil {
		t.Fatal("second TUI toggleWebRemote returned a command for attached standalone host")
	}
	if !strings.Contains(m2.renderHeader(100), "local (attached)") {
		t.Fatalf("header = %q, want local (attached)", m2.renderHeader(100))
	}
	if !strings.Contains(m2.renderSettings(100), "attached to local TUI") {
		t.Fatalf("settings = %q, want attached to local TUI", m2.renderSettings(100))
	}
	// First TUI's runtime must still answer normally.
	if _, err := first.Status(); err != nil {
		t.Fatalf("first runtime broken after second TUI toggle: %v", err)
	}
}

func TestNoScanInProcessMigratesOldSchema(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_ENV", "test")
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	t.Setenv("TOKENPULSE_CONFIG_PATH", filepath.Join(dir, "config.toml"))

	seed := filepath.Join(dir, "seed.db")
	store := usage.NewStore(seed)
	if _, err := store.IngestMessages([]provider.UnifiedMessage{
		provider.NewMessage("claude", "claude-sonnet-4-5", "anthropic", "s1", "k1",
			time.Now().UnixMilli(), provider.TokenBreakdown{Input: 100, Output: 50}),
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

	manager, _ := config.New()
	cfg, _ := manager.Load()
	scanner, _ := scan.New(dir)
	lock, err := rt.AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newInProcess(Options{DataDir: dir, Scanner: scanner, Config: cfg, ConfigManager: manager, NoScan: true}, lock, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	result, err := client.Usage(report.Params{Preset: "today", Agents: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Days) != 1 {
		t.Fatalf("today days = %+v, want one day", result.Days)
	}
}

func TestWebToggleResubscribesAndFetchesConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TOKENPULSE_ENV", "test")
	t.Setenv("TOKENPULSE_DATA_DIR", dir)
	t.Setenv("TOKENPULSE_CONFIG_PATH", filepath.Join(dir, "config.toml"))

	manager, _ := config.New()
	cfg, _ := manager.Load()
	scanner, _ := scan.New(dir)
	lock, err := rt.AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	client, err := newInProcess(Options{DataDir: dir, Scanner: scanner, Config: cfg, ConfigManager: manager, NoScan: true}, lock, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	m := newModel(Options{DataDir: dir, Scanner: scanner, Config: cfg, ConfigManager: manager, NoScan: true}, client)
	// Error path must restore client and resubscribe events.
	_, cmd := m.Update(webToggleMsg{client: client, err: errors.New("boom")})
	if cmd == nil || m.eventCh == nil {
		t.Fatal("webToggleMsg error did not resubscribe events")
	}
	// Success path must resubscribe events and schedule config fetch.
	_, cmd = m.Update(webToggleMsg{client: client, toast: "ok"})
	if cmd == nil || m.eventCh == nil {
		t.Fatal("webToggleMsg success did not resubscribe events")
	}
}

// Protects tui-usage.md "Range and filter": Overview, Models and Daily all
// show the shared range presets and resolved dates under the tabs.
func TestRangeBarOnRangePages(t *testing.T) {
	h := startTUI(t, newLedger(t, []ledgerRow{{date: today(), model: "claude-sonnet-4-5", tokens: 100}}))
	for _, page := range []string{"Models", "Daily"} {
		h.key("tab")
		found := false
		for _, line := range h.screen() {
			if strings.Contains(line, "1 today") && strings.Contains(line, "→") {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s page has no range bar", page)
		}
	}
}

// Protects tui-usage.md "Overview": a long Y-axis label stays inside the
// chart, so it cannot overwrite the block's left border.
func TestOverviewChartKeepsLeftBorder(t *testing.T) {
	h := startTUI(t, newLedger(t, []ledgerRow{{
		date: today().AddDate(0, 0, -1), model: "claude-sonnet-4-5", tokens: 910_000_000,
	}}))
	lines := h.screen()
	for index, line := range lines {
		if strings.Contains(line, "Token Usage") && strings.HasPrefix(line, "┌") {
			if index+1 >= len(lines) {
				t.Fatal("chart has no content row")
			}
			if !strings.HasPrefix(lines[index+1], "│") {
				t.Fatalf("chart row overwrote the left border: %q", lines[index+1])
			}
			return
		}
	}
	t.Fatal("chart block not found")
}

// Protects tui-usage.md "Keeper": the card's model and last run come from the
// newest execution record of that agent, not the oldest.
func TestKeeperUsesNewestRecord(t *testing.T) {
	cfg := config.Default()
	now := time.Now()
	records := []keeper.ExecutionRecord{
		{Agent: "codex", Model: "newer", Timestamp: now.Add(-time.Hour), Success: true, DurationMs: 200},
		{Agent: "codex", Model: "older", Timestamp: now.Add(-2 * time.Hour), Success: true, DurationMs: 100},
	}
	m := &model{opts: Options{Config: cfg}, cfg: cfg, themeOverride: -1, width: 180, height: 60}
	next, _ := m.Update(keeperLogMsg{records: records})
	out := next.(*model).renderKeeper(180)
	if !strings.Contains(out, "Model: newer") {
		t.Fatalf("Keeper card did not pick the newest record:\n%s", out)
	}
}

func TestOverviewTopModelsCostShare(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now, model: "claude-sonnet-4-5", tokens: 100_000, cost: 3},
		{date: now, model: "gpt-5", tokens: 300_000, cost: 1},
	}))
	h.key("c")
	lines := h.screen()
	if !hasLine(lines, "claude-sonnet-4-5", "75.00%") || !hasLine(lines, "gpt-5", "25.00%") {
		t.Fatalf("Overview cost mode did not compute cost share:\n%s", strings.Join(lines, "\n"))
	}
}

func TestActivityReloadsAfterUsageUpdated(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now, model: "claude-sonnet-4-5", tokens: 500, cost: 1},
	}))
	h.key("tab", "tab", "tab")
	before := len(h.client.usage())
	h.send(eventMsg{event: rt.Event{Type: "usage_updated"}})
	if len(h.client.usage()) <= before {
		t.Fatalf("Activity did not reload after usage_updated; calls = %d", len(h.client.usage()))
	}
	if !h.m.(*model).activityLoaded {
		t.Fatal("Activity stayed unloaded after usage_updated")
	}
}

func TestDailyTodayJumpRespectsSharedSort(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now.AddDate(0, 0, -2), model: "claude-sonnet-4-5", tokens: 5000, cost: 50},
		{date: now, model: "claude-sonnet-4-5", tokens: 100, cost: 1},
	}))
	h.key("tab", "tab")
	m := h.m.(*model)
	if m.sortField != sortTokens {
		t.Fatalf("sortField = %d, want sortTokens (%d)", m.sortField, sortTokens)
	}
	h.key("n")
	days := m.sortedDays()
	if got := days[m.dailySel].Date; got != ymd(now) {
		t.Fatalf("after `n` on Daily (tokens sort), selected date = %s, want %s", got, ymd(now))
	}
}

func TestModelDetailScrolls(t *testing.T) {
	cfg := config.Default()
	agents := make([]report.AgentTotals, 12)
	for i := range agents {
		agents[i] = report.AgentTotals{Agent: "claude", Totals: report.Totals{Tokens: int64(100 + i), Cost: float64(i)}}
	}
	m := &model{
		opts:   Options{Config: cfg},
		cfg:    cfg,
		width:  100,
		height: 16,
		report: report.Report{Range: report.Range{From: "2026-11-01", To: "2026-11-27"}},
		modelDetail: &report.ModelDetail{
			Model:   "claude-sonnet-4-5",
			Company: "anthropic",
			Agents:  agents,
		},
	}
	top := m.View()
	m.detailScroll = 20
	scrolled := m.View()
	if top == scrolled {
		t.Fatal("drawModelDetail ignored detailScroll")
	}
	if !strings.Contains(scrolled, "Esc closes") {
		t.Fatalf("scrolled model detail did not reveal bottom line:\n%s", scrolled)
	}
}

func TestReportErrorClearsStaleAndRendersOnOverviewAndModels(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now, model: "claude-sonnet-4-5", tokens: 500, cost: 2},
	}))
	m := h.m.(*model)
	key := m.rangeKey()
	h.send(reportMsg{key: key, err: errors.New("server unreachable")})
	if len(m.report.Models) != 0 {
		t.Fatalf("stale report retained after error: %+v", m.report.Models)
	}
	if out := strings.Join(h.screen(), "\n"); !strings.Contains(out, "server unreachable") {
		t.Fatalf("Overview did not render reportErr:\n%s", out)
	}
	m.tab = tabModels
	if out := strings.Join(h.screen(), "\n"); !strings.Contains(out, "server unreachable") {
		t.Fatalf("Models did not render reportErr:\n%s", out)
	}
}

func TestScanAntigravityDisabledExcludesAntigravity(t *testing.T) {
	cfg := config.Default()
	cfg.Display.ScanAntigravity = false
	m := newModel(Options{Config: cfg}, nil)
	if m.agents["antigravity"] {
		t.Fatal("antigravity should be deselected when scan_antigravity is false")
	}
}

func TestAutoThemeParsersAndLiveRefresh(t *testing.T) {
	if mode, ok := parseBusctlColorScheme("v v u 1\n"); !ok || mode != 0 {
		t.Errorf("busctl dark = (%d, %v), want (0, true)", mode, ok)
	}
	if mode, ok := parseBusctlColorScheme("v v u 2\n"); !ok || mode != 1 {
		t.Errorf("busctl light = (%d, %v), want (1, true)", mode, ok)
	}
	if mode, ok := parseGsettingsColorScheme("'prefer-light'\n"); !ok || mode != 1 {
		t.Errorf("gsettings light = (%d, %v), want (1, true)", mode, ok)
	}
	t.Setenv("TOKENPULSE_THEME", "")
	t.Setenv("COLORFGBG", "")
	t.Setenv("TERM_BACKGROUND", "")
	cfg := config.Default()
	cfg.Display.Theme = config.ThemeAuto
	m := newModel(Options{Config: cfg}, nil)
	m.handleTheme(themeMsg{mode: 1})
	if m.theme().mode != 1 {
		t.Fatalf("OS light did not switch auto theme")
	}
	m.handleTheme(themeMsg{mode: 0})
	if m.theme().mode != 0 {
		t.Fatalf("OS dark did not switch auto theme")
	}
	m.handleTheme(themeMsg{mode: 1})
	if m.theme().mode != 1 {
		t.Fatalf("OS switch back to light did not switch auto theme")
	}
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b")})
	if m.theme().mode != 0 {
		t.Fatalf("manual 'b' toggle did not flip to dark")
	}
	m.handleTheme(themeMsg{mode: 1})
	if m.theme().mode != 0 {
		t.Fatalf("themeMsg overwrote manual 'b' theme override")
	}
}

func TestStaleModelDetailResponseIgnored(t *testing.T) {
	cfg := config.Default()
	m := newModel(Options{Config: cfg}, nil)
	m.detailSeq = 2
	key := m.rangeKey()
	m.Update(modelDetailMsg{key: key, purpose: "detail", seq: 1, value: report.ModelDetail{Model: "old-model"}})
	if m.modelDetail != nil {
		t.Fatalf("stale modelDetailMsg was accepted: %+v", m.modelDetail)
	}
	m.Update(modelDetailMsg{key: key, purpose: "detail", seq: 2, value: report.ModelDetail{Model: "new-model"}})
	if m.modelDetail == nil || m.modelDetail.Model != "new-model" {
		t.Fatalf("current modelDetailMsg was not accepted: %+v", m.modelDetail)
	}
}

func TestQuotaCompactRenderingAtSmallHeight(t *testing.T) {
	cfg := config.Default()
	m := &model{
		opts:   Options{Config: cfg},
		cfg:    cfg,
		width:  80,
		height: 20,
		tab:    tabQuota,
		snapshots: []provider.QuotaSnapshot{
			{Provider: "claude", Windows: []provider.RateWindow{{Label: "5h", UsedPercent: 20}}},
			{Provider: "codex", Windows: []provider.RateWindow{{Label: "5h", UsedPercent: 40}}},
			{Provider: "opencode", Windows: []provider.RateWindow{{Label: "5h", UsedPercent: 60}}},
			{Provider: "antigravity", Windows: []provider.RateWindow{{Label: "5h", UsedPercent: 80}}},
		},
	}
	out := ansi.ReplaceAllString(m.View(), "")
	for _, name := range []string{"CLAUDE CODE", "CODEX", "OPENCODE GO", "ANTIGRAVITY"} {
		if !strings.Contains(out, name) {
			t.Fatalf("80x20 Quota view omitted %q:\n%s", name, out)
		}
	}
}

func TestKeeperFailedRemoteRecordHidesOmittedFields(t *testing.T) {
	cfg := config.Default()
	m := &model{
		opts: Options{Config: cfg},
		cfg:  cfg,
		keeperLog: []keeper.ExecutionRecord{{
			Agent:         "claude",
			Timestamp:     time.Now(),
			Success:       false,
			OutputSnippet: "auth failed",
		}},
	}
	out := ansi.ReplaceAllString(m.renderKeeper(120), "")
	if strings.Contains(out, "0ms") || strings.Contains(out, "exit ERR") {
		t.Fatalf("failed remote Keeper record printed fabricated fields:\n%s", out)
	}
	if !strings.Contains(out, "✗ Failed") {
		t.Fatalf("failed Keeper record missing status:\n%s", out)
	}
}

func TestMouseTabClickMatchesDrawnColumns(t *testing.T) {
	cfg := config.Default()
	m := newModel(Options{Config: cfg}, nil)
	m.width, m.height = 180, 60
	inner := rect{x: 0, y: 4, w: 180, h: 3}.inner()
	for expected, col := range splitH(inner, tabCount) {
		m.tab = (expected + 1) % tabCount
		m.handleMouse(tea.MouseMsg{X: col.x, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
		if m.tab != expected {
			t.Fatalf("clicking x=%d (start of tab %d) selected tab %d", col.x, expected, m.tab)
		}
	}
}

func TestOverviewSmallNonZeroBarRenders(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now.AddDate(0, 0, -1), model: "claude-sonnet-4-5", tokens: 1_000_000},
		{date: now, model: "claude-sonnet-4-5", tokens: 100},
	}))
	out := strings.Join(h.screen(), "\n")
	if !strings.Contains(out, "▁") {
		t.Fatalf("tiny non-zero day did not render a 1/8 block:\n%s", out)
	}
}

func TestTableRowsAndScrollHint(t *testing.T) {
	if visible, show := tableRows(5, 10); visible != 10 || show {
		t.Fatalf("tableRows(5, 10) = (%d, %v), want (10, false)", visible, show)
	}
	if visible, show := tableRows(10, 10); visible != 10 || show {
		t.Fatalf("tableRows(10, 10) = (%d, %v), want (10, false)", visible, show)
	}
	if visible, show := tableRows(11, 10); visible != 9 || !show {
		t.Fatalf("tableRows(11, 10) = (%d, %v), want (9, true)", visible, show)
	}
	if visible, show := tableRows(11, 1); visible != 1 || show {
		t.Fatalf("tableRows(11, 1) = (%d, %v), want (1, false)", visible, show)
	}
	if got := scrollHint(0, 5, 5); got != "" {
		t.Fatalf("scrollHint when all rows fit = %q, want empty", got)
	}
	if got := scrollHint(0, 0, 5); got != "" {
		t.Fatalf("scrollHint with visible=0 = %q, want empty", got)
	}
	if got := scrollHint(0, 9, 11); !strings.Contains(got, "↓ scroll 1-9 / 11") {
		t.Fatalf("scrollHint overflow = %q, want down scroll hint", got)
	}
}

func TestActivityLegendClickToggleAndRightBorderClip(t *testing.T) {
	now := today()
	h := startTUI(t, newLedger(t, []ledgerRow{
		{date: now.AddDate(0, 0, -2), model: "claude-sonnet-4-5", tokens: 200_000_000, cost: 20},
		{date: now, model: "claude-sonnet-4-5", tokens: 500_000_000, cost: 50},
	}))
	m := h.m.(*model)
	m.switchTab(tabActivity - m.tab)
	h.run(m.currentTabCmd())
	h.send(tea.WindowSizeMsg{Width: 80, Height: 40})

	body := rect{x: 0, y: 7, w: 80, h: 30}
	inner := activityHeatArea(body).inner()
	_, _, fromText, toText, ok := m.heatmapBounds()
	if !ok {
		t.Fatal("heatmapBounds returned false")
	}
	_, legendX, footerY, ok := heatmapFooterLayout(inner, fromText, toText)
	if !ok {
		t.Fatal("heatmapFooterLayout returned false at 80x40")
	}

	clickX := legendX + 4*2
	h.send(tea.MouseMsg{X: clickX, Y: footerY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.activityLegend != 4 {
		t.Fatalf("activityLegend = %d, want 4", m.activityLegend)
	}
	lines := h.screen()
	if footerY >= len(lines) {
		t.Fatalf("footerY=%d out of range (%d lines)", footerY, len(lines))
	}
	footerRunes := []rune(lines[footerY])
	if got := footerRunes[len(footerRunes)-1]; got != '│' {
		t.Fatalf("legend label overwrote right border: line=%q", lines[footerY])
	}
	if !strings.Contains(lines[footerY], "Level 5: 400.00 M - 500.00 M") {
		t.Fatalf("80-col footer truncated full legend range: line=%q", lines[footerY])
	}

	h.send(tea.MouseMsg{X: clickX, Y: footerY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.activityLegend != -1 {
		t.Fatalf("second click did not clear activityLegend, got %d", m.activityLegend)
	}

	h.send(tea.MouseMsg{X: clickX, Y: footerY, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	h.key("c")
	if m.activityLegend != -1 {
		t.Fatalf("pressing 'c' did not clear activityLegend, got %d", m.activityLegend)
	}
}

func TestParseDarwinAppearance(t *testing.T) {
	if mode, ok := parseDarwinAppearance([]byte("Dark\n"), nil, nil); !ok || mode != 0 {
		t.Fatalf("Dark = (%d, %v), want (0, true)", mode, ok)
	}
	missing := &exec.ExitError{Stderr: []byte("The domain/default pair of (kCFPreferencesAnyApplication, AppleInterfaceStyle) does not exist\n")}
	if mode, ok := parseDarwinAppearance(nil, missing, nil); !ok || mode != 1 {
		t.Fatalf("missing key = (%d, %v), want (1, true)", mode, ok)
	}
	if _, ok := parseDarwinAppearance(nil, errors.New("exec failed"), nil); ok {
		t.Fatal("exec failure should return ok=false")
	}
	if _, ok := parseDarwinAppearance(nil, missing, context.DeadlineExceeded); ok {
		t.Fatal("timeout should return ok=false")
	}
}
