package remote

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/config"
	"github.com/fangwangme/tokenpulse/internal/keeper"
	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/quota"
	"github.com/fangwangme/tokenpulse/internal/report"
)

func TestAcceptanceConcurrentUsageAndQuotaNoRaceAndNoMutation(t *testing.T) {
	server := testServer(t)
	now := time.Now().Local()
	msg := provider.NewMessage("antigravity", "gemini-3-8-flash", "google", "s1", "m1", now.UnixMilli(), provider.TokenBreakdown{Input: 100, Output: 50})
	msg.ParserVersion = "antigravity-v9"
	if _, err := server.Runtime.Scanner.Store.IngestMessages([]provider.UnifiedMessage{msg}, func(string, string, string, provider.TokenBreakdown) (float64, bool) {
		return 0.5, true
	}); err != nil {
		t.Fatal(err)
	}
	server.Runtime.MarkScanned(now.UnixMilli(), now)

	period := int64(5 * time.Hour / time.Millisecond)
	server.Runtime.ApplyQuotaResults([]quota.FetchResult{{
		Provider:  "codex",
		FetchedAt: now.UTC(),
		Snapshot: &provider.QuotaSnapshot{
			Provider:  "codex",
			Account:   "dev@example.com",
			FetchedAt: now.UTC(),
			Windows: []provider.RateWindow{
				{ID: "weekly", Label: "Weekly (7d)", UsedPercent: 20},
				{ID: "session", Label: "Session (5h)", UsedPercent: 10, PeriodMs: &period},
			},
		},
	}})

	cookie := pair(t, server)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			req := request(http.MethodGet, "https://tokenpulse.test/api/usage?preset=today&agents=agy", "")
			req.AddCookie(cookie)
			rec := perform(server, req)
			if rec.Code != http.StatusOK {
				t.Errorf("/api/usage status = %d: %s", rec.Code, rec.Body.String())
			}
		}()
		go func() {
			defer wg.Done()
			req := request(http.MethodGet, "https://tokenpulse.test/api/quota", "")
			req.AddCookie(cookie)
			rec := perform(server, req)
			if rec.Code != http.StatusOK {
				t.Errorf("/api/quota status = %d: %s", rec.Code, rec.Body.String())
			}
		}()
	}
	wg.Wait()

	internalReport, err := server.Runtime.Usage(report.Params{Preset: "today", Agents: []string{"antigravity"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(internalReport.Models) != 1 || len(internalReport.Models[0].Agents) != 1 || internalReport.Models[0].Agents[0] != "antigravity" {
		t.Fatalf("internal report cache polluted by HTTP mapping: %+v", internalReport.Models)
	}
}

func TestAcceptanceQuotaAPIStripsAccountWhenDisplayNone(t *testing.T) {
	server := testServer(t)
	cfg := config.Default()
	cfg.Display.AccountDisplay = config.AccountNone
	if err := server.Runtime.Config.Save(&cfg); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	server.Runtime.ApplyQuotaResults([]quota.FetchResult{
		{
			Provider:  "codex",
			FetchedAt: now,
			Snapshot:  &provider.QuotaSnapshot{Provider: "codex", Account: "codex@example.com", FetchedAt: now},
		},
		{
			Provider:  "antigravity",
			FetchedAt: now,
			Snapshot:  &provider.QuotaSnapshot{Provider: "antigravity", Account: "agy@example.com", FetchedAt: now},
		},
	})

	cookie := pair(t, server)
	req := request(http.MethodGet, "https://tokenpulse.test/api/quota", "")
	req.AddCookie(cookie)
	rec := perform(server, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/quota status = %d: %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Providers []struct {
			Provider string `json:"provider"`
			Snapshot *struct {
				Account string `json:"account"`
			} `json:"snapshot"`
		} `json:"providers"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, p := range payload.Providers {
		if p.Snapshot != nil && p.Snapshot.Account != "" {
			t.Fatalf("provider %s leaked account %q when account_display=none", p.Provider, p.Snapshot.Account)
		}
	}
}

func TestAcceptanceSocketClientKeeperRecordsPreservesTriggerAndNewestOrder(t *testing.T) {
	server := testServer(t)
	t1 := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	for _, rec := range []keeper.ExecutionRecord{
		{Agent: "claude", Trigger: keeper.TriggerDaily, Model: "m1", Timestamp: t1, Success: true, OutputSnippet: "first"},
		{Agent: "codex", Trigger: keeper.TriggerWeekly, Model: "m2", Timestamp: t2, Success: true, OutputSnippet: "second"},
		{Agent: "antigravity", Trigger: keeper.TriggerManual, Model: "m3", Timestamp: t3, Success: true, OutputSnippet: "third"},
	} {
		if err := server.Runtime.Keeper.History.Record(rec); err != nil {
			t.Fatal(err)
		}
	}

	stopSocket, err := StartLocalSocket(server.Runtime, server.DataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer stopSocket()

	client := NewSocketClient(NewLocalClient(server.DataDir))
	got, err := client.KeeperRecords(2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d keeper records, want 2: %+v", len(got), got)
	}
	seenManual := false
	seenWeekly := false
	for _, rec := range got {
		if rec.OutputSnippet == "first" {
			t.Fatalf("KeeperRecords(2) returned oldest record instead of newest two: %+v", got)
		}
		if rec.OutputSnippet == "third" {
			if rec.Trigger != keeper.TriggerManual {
				t.Fatalf("third record trigger = %q, want %q", rec.Trigger, keeper.TriggerManual)
			}
			seenManual = true
		}
		if rec.OutputSnippet == "second" {
			if rec.Trigger != keeper.TriggerWeekly {
				t.Fatalf("second record trigger = %q, want %q", rec.Trigger, keeper.TriggerWeekly)
			}
			seenWeekly = true
		}
	}
	if !seenManual || !seenWeekly {
		t.Fatalf("expected newest two records (weekly + manual), got %+v", got)
	}
}

func TestAcceptanceMalformedConfigSurfacesError(t *testing.T) {
	server := testServer(t)
	cfgPath := filepath.Join(server.DataDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("this is = [not valid toml"), 0o600); err != nil {
		t.Fatal(err)
	}

	cookie := pair(t, server)
	req := request(http.MethodGet, "https://tokenpulse.test/api/state", "")
	req.AddCookie(cookie)
	rec := perform(server, req)
	if rec.Code == http.StatusOK {
		var payload map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		msg, _ := payload["configError"].(string)
		if msg == "" {
			t.Fatalf("/api/state silently succeeded with no configError on malformed config.toml: %s", rec.Body.String())
		}
	}
}

func TestAcceptanceAutoRefreshZeroAcceptedByRemoteSettings(t *testing.T) {
	server := testServer(t)
	cookie := pair(t, server)

	req := request(http.MethodPatch, "https://tokenpulse.test/api/settings", `{"display.auto_refresh_secs":0}`)
	req.AddCookie(cookie)
	req.Header.Set("Origin", "https://tokenpulse.test")
	rec := perform(server, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH display.auto_refresh_secs=0 status = %d: %s", rec.Code, rec.Body.String())
	}

	cfg, err := server.Runtime.Config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Display.AutoRefreshSecs != 0 {
		t.Fatalf("saved AutoRefreshSecs = %d, want 0", cfg.Display.AutoRefreshSecs)
	}
}
