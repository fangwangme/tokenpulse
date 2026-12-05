package keeper

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/config"
	"github.com/fangwangme/tokenpulse/internal/provider"
)

func TestAcceptanceUnresolvedModelRecordedInHistory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	cfg := config.Default().Keeper
	cfg.Enabled = true
	agentCfg := cfg.Agents["claude"]
	agentCfg.Command = `false --model {model} "{prompt}"`
	cfg.Agents["claude"] = agentCfg
	engine := NewEngine(cfg, filepath.Join(dir, "keeper_state.json"))
	engine.DataDir = dir
	engine.History = NewHistory(filepath.Join(dir, "tokenpulse.db"))

	record := engine.Execute(Request{
		Agent:   "claude",
		Key:     "claude",
		Trigger: TriggerManual,
		Config:  agentCfg,
	})
	if record.Success || record.Model != "unresolved" {
		t.Fatalf("unexpected record: %+v", record)
	}

	recent := engine.History.Recent(10)
	if len(recent) == 0 {
		t.Fatal("model-resolution failure was not recorded in keeper_executions history")
	}
	if recent[len(recent)-1].Model != "unresolved" || recent[len(recent)-1].Success {
		t.Fatalf("recorded entry = %+v, want unresolved failure", recent[len(recent)-1])
	}
}

func TestAcceptanceTimeoutKillsChildProcessGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	command := "sleep 30 & echo $! > " + pidFile + "; wait"

	ok, _, _ := runCommand(command, 250*time.Millisecond)
	if ok {
		t.Fatal("expected command to time out")
	}

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("child pid file not written: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid child pid %q: %v", string(raw), err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("orphan child process %d survived Keeper command timeout", pid)
}

func dailyRetryTestConfig(wakeup string) config.KeeperConfig {
	cfg := config.Default().Keeper
	cfg.Enabled = true
	for name, agent := range cfg.Agents {
		agent.SessionKeeperEnabled = name == "claude"
		agent.WeeklyKeeperEnabled = false
		agent.DailyWakeupTime = wakeup
		cfg.Agents[name] = agent
	}
	return cfg
}

func TestAcceptanceDailyFailureAllowsRetry(t *testing.T) {
	dir := t.TempDir()
	engine := NewEngine(dailyRetryTestConfig("10:30"), filepath.Join(dir, "keeper_state.json"))

	firstTime := time.Date(2026, 11, 25, 10, 35, 0, 0, time.Local)
	reqs := engine.CheckScheduled(nil, firstTime)
	if len(reqs) != 1 || reqs[0].Agent != "claude" || reqs[0].Trigger != TriggerDaily {
		t.Fatalf("initial daily requests = %+v, want 1 claude daily request", reqs)
	}

	engine.Finish(reqs[0], ExecutionRecord{
		Agent:     "claude",
		Trigger:   TriggerDaily,
		Timestamp: firstTime,
		Success:   false,
	})

	laterTime := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	retryReqs := engine.CheckScheduled(nil, laterTime)
	if len(retryReqs) != 1 || retryReqs[0].Agent != "claude" || retryReqs[0].Trigger != TriggerDaily {
		t.Fatalf("retry daily requests after failure = %+v, want 1 claude daily retry", retryReqs)
	}
}

func TestAcceptanceDailyRetryStopsAfterBackoff(t *testing.T) {
	dir := t.TempDir()
	engine := NewEngine(dailyRetryTestConfig("10:30"), filepath.Join(dir, "keeper_state.json"))

	first := time.Date(2026, 11, 25, 10, 35, 0, 0, time.Local)
	reqs := engine.CheckScheduled(nil, first)
	if len(reqs) != 1 {
		t.Fatalf("initial daily requests = %+v", reqs)
	}
	engine.Finish(reqs[0], ExecutionRecord{Timestamp: first, Success: false})

	for _, retryAt := range []time.Time{
		time.Date(2026, 11, 25, 10, 50, 0, 0, time.Local),
		time.Date(2026, 11, 25, 11, 20, 0, 0, time.Local),
		time.Date(2026, 11, 25, 12, 20, 0, 0, time.Local),
	} {
		reqs = engine.CheckScheduled(nil, retryAt)
		if len(reqs) != 1 || reqs[0].Trigger != TriggerDaily {
			t.Fatalf("retry at %s = %+v", retryAt.Format("15:04"), reqs)
		}
		engine.Finish(reqs[0], ExecutionRecord{Timestamp: retryAt, Success: false})
	}

	after := time.Date(2026, 11, 25, 12, 21, 0, 0, time.Local)
	if reqs = engine.CheckScheduled(nil, after); len(reqs) != 0 {
		t.Fatalf("retry after three backoff attempts = %+v", reqs)
	}
	nextDay := time.Date(2026, 11, 26, 10, 35, 0, 0, time.Local)
	reqs = engine.CheckScheduled(nil, nextDay)
	if len(reqs) != 1 || reqs[0].Trigger != TriggerDaily {
		t.Fatalf("next day daily request = %+v", reqs)
	}
}

func TestAcceptanceDailyRetryDoesNotCrossMidnight(t *testing.T) {
	dir := t.TempDir()
	engine := NewEngine(dailyRetryTestConfig("23:45"), filepath.Join(dir, "keeper_state.json"))

	firstTime := time.Date(2026, 11, 25, 23, 50, 0, 0, time.Local)
	reqs := engine.CheckScheduled(nil, firstTime)
	if len(reqs) != 1 || reqs[0].Agent != "claude" || reqs[0].Trigger != TriggerDaily {
		t.Fatalf("initial daily requests = %+v, want 1 claude daily request", reqs)
	}
	engine.Finish(reqs[0], ExecutionRecord{
		Agent:     "claude",
		Trigger:   TriggerDaily,
		Timestamp: firstTime,
		Success:   false,
	})

	afterMidnight := time.Date(2026, 11, 26, 0, 5, 0, 0, time.Local)
	if retryReqs := engine.CheckScheduled(nil, afterMidnight); len(retryReqs) != 0 {
		t.Fatalf("retry crossed midnight: %+v", retryReqs)
	}
	nextDay := time.Date(2026, 11, 26, 23, 50, 0, 0, time.Local)
	nextReqs := engine.CheckScheduled(nil, nextDay)
	if len(nextReqs) != 1 || nextReqs[0].Agent != "claude" || nextReqs[0].Trigger != TriggerDaily {
		t.Fatalf("next day daily requests = %+v, want 1 claude daily request", nextReqs)
	}
}

func TestAcceptanceTimeoutReturnsWhenGrandchildHoldsPipes(t *testing.T) {
	if _, err := exec.LookPath("setsid"); err != nil {
		t.Skip("setsid is unavailable")
	}
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	command := "setsid sh -c 'echo $$ > " + pidFile + "; sleep 30' & wait"
	started := time.Now()
	ok, _, _ := runCommand(command, 100*time.Millisecond)
	if ok {
		t.Fatal("expected the command to time out")
	}
	if elapsed := time.Since(started); elapsed > 15*time.Second {
		t.Fatalf("timeout path blocked for %s", elapsed)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	})
}

func TestAcceptanceWeeklyFailureClearedOnSuccessSurvivesReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keeper_state.json")
	state := TriggerState{
		DailyTriggered:  map[string]string{},
		DailyRetryAfter: map[string]time.Time{},
		DailyRetryCount: map[string]int{},
		WeeklyTriggered: map[string]time.Time{},
		WeeklyFailed:    map[string]bool{"claude": false, "antigravity:g1": true},
	}
	state.Save(path)
	loaded := LoadState(path)
	if _, ok := loaded.WeeklyFailed["claude"]; ok {
		t.Fatal("weekly_failed=false was serialized and restored as failed")
	}
	if !loaded.WeeklyFailed["antigravity:g1"] {
		t.Fatal("weekly_failed=true was lost")
	}

	cfg := config.Default().Keeper
	cfg.Enabled = true
	engine := NewEngine(cfg, path)
	engine.State.WeeklyFailed["claude"] = true
	engine.Finish(Request{Agent: "claude", Key: "claude", Trigger: TriggerWeekly}, ExecutionRecord{Success: true})
	reloaded := LoadState(path)
	if _, ok := reloaded.WeeklyFailed["claude"]; ok {
		t.Fatal("successful weekly finish restored a failed entry")
	}

	engine.State.WeeklyFailed["claude"] = true
	snapshot := provider.QuotaSnapshot{
		Provider: "claude",
		Windows:  []provider.RateWindow{{Label: "7d", UsedPercent: 0}},
	}
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	if reqs := engine.CheckQuota([]provider.QuotaSnapshot{snapshot}, now); len(reqs) != 1 {
		t.Fatalf("weekly quota requests = %+v, want 1", reqs)
	}
	afterQuota := LoadState(path)
	if _, ok := afterQuota.WeeklyFailed["claude"]; ok {
		t.Fatal("weekly quota start restored a failed entry")
	}
}
