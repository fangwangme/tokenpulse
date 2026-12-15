package keeper

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/config"
)

// Protects remote.md "Keeper": the scheduler, manual pings, completion and
// readers may run concurrently without touching Config or the trigger maps
// under different locks.
func TestEngineConcurrentStateAccess(t *testing.T) {
	cfg := config.Default().Keeper
	cfg.Enabled = true
	for agent, value := range cfg.Agents {
		value.SessionKeeperEnabled = true
		value.WeeklyKeeperEnabled = true
		value.DailyWakeupTime = "10:30"
		cfg.Agents[agent] = value
	}
	engine := NewEngine(cfg, filepath.Join(t.TempDir(), "keeper_state.json"))
	now := time.Date(2026, 11, 26, 11, 0, 0, 0, time.Local)

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = engine.CheckScheduled(nil, now)
			_ = engine.CheckQuota(nil, now)
			request, err := engine.Manual("claude", "")
			if err == nil {
				engine.Finish(request, ExecutionRecord{Success: true})
			}
			engine.InFlightAgent("claude")
			_, _ = engine.WeeklyTriggered("claude")
			_ = engine.StateSnapshot()
			engine.UpdateConfig(cfg)
			engine.Persist()
		}()
	}
	wg.Wait()
}

func TestAntigravityGroupModelSelection(t *testing.T) {
	dataDir := t.TempDir()
	binDir := filepath.Join(dataDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	agyScript := `#!/bin/sh
cat <<'MODELS'
gemini-4-carbon-low	Gemini 4 Carbon (Low)
gemini-4-hydrogen-low	Gemini 4 Hydrogen (Low)
gemini-4-neon-low	Gemini 4 Neon (Low)
claude-sonnet-5-5-low	Claude Sonnet 5.5 (Low)
claude-fable-5-5-low	Claude Fable 5.5 (Low)
gpt-6-1-sol-low	GPT 6.1 Sol (Low)
gpt-6-1-terra-low	GPT 6.1 Terra (Low)
MODELS
`
	if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(agyScript), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	prices := `{"schemaVersion":1,"entries":{
		"gemini-4-carbon":{"output":20},
		"gemini-4-hydrogen":{"output":7.5},
		"gemini-4-neon":{"output":15},
		"claude-sonnet-5-5":{"output":10},
		"claude-fable-5-5":{"output":30},
		"gpt-6-1-sol":{"output":10},
		"gpt-6-1-terra":{"output":5}
	}}`
	if err := os.WriteFile(filepath.Join(dataDir, "pricing-cache.json"), []byte(prices), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default().Keeper
	agentCfg := cfg.Agents["antigravity"]
	agentCfg.Command = "true --model {model}"
	cfg.Agents["antigravity"] = agentCfg
	engine := NewEngine(cfg, filepath.Join(dataDir, "keeper_state.json"))
	engine.DataDir = dataDir
	engine.History = nil

	groups := []string{"Gemini", "Claude", "GPT"}
	for _, tc := range []struct {
		group string
		want  string
	}{
		{"Gemini", "gemini-4-hydrogen-low"},
		{"Claude", "claude-sonnet-5-5-low"},
		{"GPT", "gpt-6-1-terra-low"},
	} {
		record := engine.Execute(Request{
			Agent: "antigravity", Key: "antigravity:" + tc.group, Trigger: TriggerManual,
			Config: agentCfg, Group: tc.group, Groups: groups,
		})
		if !record.Success || record.Model != tc.want {
			t.Errorf("group %s resolved %q success=%v, want %q", tc.group, record.Model, record.Success, tc.want)
		}
	}
}

func TestInFlightAgentIncludesQuotaGroups(t *testing.T) {
	engine := NewEngine(config.Default().Keeper, filepath.Join(t.TempDir(), "keeper_state.json"))
	request, err := engine.Manual("antigravity", "Gemini")
	if err != nil {
		t.Fatal(err)
	}
	if !engine.InFlightAgent("antigravity") {
		t.Fatal("group ping was not reported as running")
	}
	if engine.InFlightAgent("claude") {
		t.Fatal("unrelated agent was reported as running")
	}
	engine.Finish(request, ExecutionRecord{Success: true})
	if engine.InFlightAgent("antigravity") {
		t.Fatal("finished group ping was still reported as running")
	}
}
