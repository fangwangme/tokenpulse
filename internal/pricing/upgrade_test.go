package pricing

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

func oldPeriodLedger(t *testing.T, dir string, cacheRead, cacheWrite float64) string {
	t.Helper()
	seedPath := filepath.Join(dir, "seed.db")
	store := usage.NewStore(seedPath)
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO model_price_periods
        (model, effective_from, input_rate, output_rate, cache_read_rate, cache_write_rate, tier, source)
        VALUES ('gpt-5', '0000-01-01', 10, 20, ?1, ?2, 'official-global', 'openai')`, cacheRead, cacheWrite); err != nil {
		db.Close()
		t.Fatal(err)
	}
	for _, column := range []string{"cache_read_set", "cache_write_set"} {
		if _, err := db.Exec("ALTER TABLE model_price_periods DROP COLUMN " + column); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if _, err := db.Exec("PRAGMA user_version = 7"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(seedPath)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "usage.db")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFreshCatalog(t *testing.T, dir string, now time.Time, price Price) {
	t.Helper()
	data, err := json.Marshal(cacheFile{
		SchemaVersion: cacheSchema,
		FetchedAt:     now.UnixMilli(),
		Entries:       map[string]Price{"gpt-5": price},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pricing-cache.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func seedHistoricalCosts(t *testing.T, path string, days []string, cost float64) *sql.DB {
	t.Helper()
	store := usage.NewStore(path)
	msgs := make([]provider.UnifiedMessage, 0, len(days))
	for i, day := range days {
		stamp, err := time.ParseInLocation("2006-01-02", day, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		msg := provider.NewMessage("openai", "gpt-5", "openai", "s1", "k"+string(rune('a'+i)),
			stamp.UnixMilli(), provider.TokenBreakdown{CacheRead: 1_000_000, CacheWrite: 1_000_000})
		msg.Date, msg.PricingDay, msg.ParserVersion = day, day, "openai-v1"
		msgs = append(msgs, msg)
	}
	if _, err := store.IngestMessages(msgs, func(string, string, string, provider.TokenBreakdown) (float64, bool) {
		return cost, true
	}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCacheSetMigrationBackfillsExplicitZeroHistory(t *testing.T) {
	dir := t.TempDir()
	path := oldPeriodLedger(t, dir, 0, 0)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	writeFreshCatalog(t, dir, now, Price{
		Input: 10, Output: 20, CacheRead: 0, CacheWrite: 0,
		CacheReadSet: true, CacheWriteSet: true, Tier: "official-global", Source: "openai",
	})
	db := seedHistoricalCosts(t, path, []string{"2026-11-24", "2026-11-25"}, 11)
	defer db.Close()
	var pending int
	if err := db.QueryRow("SELECT COUNT(*) FROM app_state WHERE key = ?1", usage.PriceCacheSetMigrationKey).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatal("schema upgrade did not mark the cache-set migration pending")
	}

	service := NewService(dir, path)
	service.Now = func() time.Time { return now }
	service.Fetch = func(string) ([]byte, error) {
		t.Fatal("fresh cache should not trigger a network fetch")
		return nil, nil
	}
	if err := service.Sync(db); err != nil {
		t.Fatal(err)
	}

	periods, err := LoadPeriods(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 1 || !periods[0].CacheReadSet || !periods[0].CacheWriteSet {
		t.Fatalf("periods = %+v, want explicit zero cache flags", periods)
	}
	for _, day := range []string{"2026-11-24", "2026-11-25"} {
		var cost float64
		if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = ?1", day).Scan(&cost); err != nil {
			t.Fatal(err)
		}
		if cost != 0 {
			t.Errorf("%s message cost = %v, want 0", day, cost)
		}
	}
	var dailyCost float64
	if err := db.QueryRow("SELECT COALESCE(SUM(cost_usd),0) FROM daily_model_usage WHERE model_id = 'gpt-5'").Scan(&dailyCost); err != nil {
		t.Fatal(err)
	}
	if dailyCost != 0 {
		t.Errorf("daily cost = %v, want 0", dailyCost)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM app_state WHERE key = ?1", usage.PriceCacheSetMigrationKey).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Error("cache set migration marker was not cleared")
	}
}

func seedCurrentPeriod(t *testing.T, path string, readSet, writeSet bool) {
	t.Helper()
	db, err := usage.NewStore(path).Open()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO model_price_periods
        (model, effective_from, input_rate, output_rate, cache_read_rate, cache_write_rate,
         cache_read_set, cache_write_set, tier, source)
        VALUES ('gpt-5', '0000-01-01', 10, 20, 0, 0, ?1, ?2, 'official-global', 'openai')`,
		boolInt(readSet), boolInt(writeSet)); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogFlagDropStartsNewPeriod(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.db")
	seedCurrentPeriod(t, path, true, true)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	yesterday := "2026-11-24"
	today := "2026-11-25"
	db := seedHistoricalCosts(t, path, []string{yesterday, today}, 0)
	defer db.Close()

	service := NewService(dir, path)
	service.Now = func() time.Time { return now }
	service.Loaded = true
	service.FetchedAt = now
	service.dirty = true
	service.Catalog = map[string]Price{"gpt-5": {
		Input: 10, Output: 20, Tier: "official-global", Source: "openai",
	}}
	if err := service.Sync(db); err != nil {
		t.Fatal(err)
	}
	periods, err := LoadPeriods(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 2 || periods[0].To != yesterday || periods[1].From != today ||
		!periods[0].CacheReadSet || periods[1].CacheReadSet {
		t.Fatalf("periods = %+v", periods)
	}
	var oldCost, newCost float64
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = ?1", yesterday).Scan(&oldCost); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = ?1", today).Scan(&newCost); err != nil {
		t.Fatal(err)
	}
	if oldCost != 0 || newCost != 11 {
		t.Fatalf("costs = old %v new %v, want 0/11", oldCost, newCost)
	}
}

func TestCatalogFlagAddStartsNewPeriodWithoutMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "usage.db")
	seedCurrentPeriod(t, path, false, false)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
	yesterday := "2026-11-24"
	today := "2026-11-25"
	db := seedHistoricalCosts(t, path, []string{yesterday, today}, 11)
	defer db.Close()

	service := NewService(dir, path)
	service.Now = func() time.Time { return now }
	service.Loaded = true
	service.FetchedAt = now
	service.dirty = true
	service.Catalog = map[string]Price{"gpt-5": {
		Input: 10, Output: 20, CacheReadSet: true, CacheWriteSet: true,
		Tier: "official-global", Source: "openai",
	}}
	if err := service.Sync(db); err != nil {
		t.Fatal(err)
	}
	periods, err := LoadPeriods(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(periods) != 2 || periods[0].To != yesterday || periods[1].From != today ||
		periods[0].CacheReadSet || !periods[1].CacheReadSet {
		t.Fatalf("periods = %+v", periods)
	}
	var oldCost, newCost float64
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = ?1", yesterday).Scan(&oldCost); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = ?1", today).Scan(&newCost); err != nil {
		t.Fatal(err)
	}
	if oldCost != 11 || newCost != 0 {
		t.Fatalf("costs = old %v new %v, want 11/0", oldCost, newCost)
	}
}

func TestCacheSetMigrationPreservesFallbackAndNormalRates(t *testing.T) {
	cases := []struct {
		name        string
		read, write float64
		price       Price
		wantCost    float64
		wantRead    bool
		wantWrite   bool
	}{
		{
			name: "unset fallback", read: 0, write: 0,
			price:    Price{Input: 10, Output: 20, Tier: "official-global", Source: "openai"},
			wantCost: 11,
		},
		{
			name: "normal nonzero rates", read: 1, write: 2,
			price: Price{Input: 10, Output: 20, CacheRead: 1, CacheWrite: 2,
				CacheReadSet: true, CacheWriteSet: true, Tier: "official-global", Source: "openai"},
			wantCost: 3, wantRead: true, wantWrite: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := oldPeriodLedger(t, dir, tc.read, tc.write)
			now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.Local)
			writeFreshCatalog(t, dir, now, tc.price)
			db := seedHistoricalCosts(t, path, []string{"2026-11-25"}, tc.wantCost)
			defer db.Close()

			service := NewService(dir, path)
			service.Now = func() time.Time { return now }
			service.Fetch = func(string) ([]byte, error) {
				t.Fatal("fresh cache should not trigger a network fetch")
				return nil, nil
			}
			if err := service.Sync(db); err != nil {
				t.Fatal(err)
			}
			periods, err := LoadPeriods(db)
			if err != nil {
				t.Fatal(err)
			}
			if len(periods) != 1 || periods[0].CacheReadSet != tc.wantRead || periods[0].CacheWriteSet != tc.wantWrite {
				t.Fatalf("periods = %+v, want flags %v/%v", periods, tc.wantRead, tc.wantWrite)
			}
			var cost float64
			if err := db.QueryRow("SELECT cost_usd FROM usage_messages WHERE date = '2026-11-25'").Scan(&cost); err != nil {
				t.Fatal(err)
			}
			if cost != tc.wantCost {
				t.Errorf("message cost = %v, want %v", cost, tc.wantCost)
			}
		})
	}
}
