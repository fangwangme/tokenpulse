package provider

import (
	"encoding/json"
	"testing"
	"time"
)

func TestAcceptanceUnmarshalCacheJSONBothShapes(t *testing.T) {
	reset := time.Date(2026, 11, 25, 18, 0, 0, 0, time.UTC)
	fetched := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	period := int64(5 * time.Hour / time.Millisecond)
	original := QuotaSnapshot{
		Provider:  "claude",
		Plan:      "max",
		Account:   "user@example.com",
		FetchedAt: fetched,
		Windows: []RateWindow{{
			ID:          "session",
			Label:       "Session (5h)",
			Family:      "Sonnet",
			UsedPercent: 42.5,
			ResetsAt:    &reset,
			PeriodMs:    &period,
		}},
	}

	cacheBytes, err := original.MarshalCacheJSON()
	if err != nil {
		t.Fatal(err)
	}
	var fromCache QuotaSnapshot
	if err := fromCache.UnmarshalCacheJSON(cacheBytes); err != nil {
		t.Fatalf("UnmarshalCacheJSON(cache shape) failed: %v", err)
	}
	if len(fromCache.Windows) != 1 || fromCache.Windows[0].UsedPercent != 42.5 || fromCache.Windows[0].ResetsAt == nil || !fromCache.FetchedAt.Equal(fetched) {
		t.Fatalf("cache shape round-trip mismatch: %+v", fromCache)
	}

	apiBytes, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var fromAPI QuotaSnapshot
	if err := fromAPI.UnmarshalCacheJSON(apiBytes); err != nil {
		t.Fatalf("UnmarshalCacheJSON(API shape) failed: %v", err)
	}
	if len(fromAPI.Windows) != 1 || fromAPI.Windows[0].UsedPercent != 42.5 || fromAPI.Windows[0].ResetsAt == nil || !fromAPI.Windows[0].ResetsAt.Equal(reset) || !fromAPI.FetchedAt.Equal(fetched) {
		t.Fatalf("API shape round-trip lost fields: %+v", fromAPI)
	}
}
