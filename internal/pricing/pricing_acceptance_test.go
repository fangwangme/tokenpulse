package pricing

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

func TestAcceptanceZeroCacheRatePreserved(t *testing.T) {
	db := testCatalogDB(t)
	service := fixedService(t)
	modelsDevJSON, err := json.Marshal(map[string]any{
		"openai": map[string]any{
			"models": map[string]any{
				"gpt-5": map[string]any{
					"id": "gpt-5",
					"cost": map[string]any{
						"input":       10.0,
						"output":      20.0,
						"cache_read":  0.0,
						"cache_write": 0.0,
					},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	service.Fetch = func(url string) ([]byte, error) {
		if url == modelsDevURL {
			return modelsDevJSON, nil
		}
		return []byte(`{}`), nil
	}
	if err := service.Sync(db); err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	costFn, err := service.CostFunc(db)
	if err != nil {
		t.Fatalf("CostFunc failed: %v", err)
	}
	got, priced := costFn("gpt-5", "openai", "2026-11-25", provider.TokenBreakdown{
		CacheRead:  1_000_000,
		CacheWrite: 1_000_000,
	})
	if !priced {
		t.Fatal("expected gpt-5 to be priced")
	}
	if math.Abs(got) > 1e-9 {
		t.Fatalf("cost for published zero cache rates = %f, want 0", got)
	}
}

func TestAcceptanceOpenAIReasoningModelsOfficial(t *testing.T) {
	service := fixedService(t)
	modelsDevJSON, err := json.Marshal(map[string]any{
		"openai": map[string]any{
			"models": map[string]any{
				"o3":      map[string]any{"id": "o3", "cost": map[string]any{"input": 2.0, "output": 8.0}},
				"o4-mini": map[string]any{"id": "o4-mini", "cost": map[string]any{"input": 1.1, "output": 4.4}},
			},
		},
		"openrouter": map[string]any{
			"models": map[string]any{
				"o3":      map[string]any{"id": "openai/o3", "cost": map[string]any{"input": 99.0, "output": 99.0}},
				"o4-mini": map[string]any{"id": "openai/o4-mini", "cost": map[string]any{"input": 99.0, "output": 99.0}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	service.Fetch = func(url string) ([]byte, error) {
		if url == modelsDevURL {
			return modelsDevJSON, nil
		}
		return []byte(`{}`), nil
	}
	if err := service.Load(true); err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	for _, model := range []string{"o3", "o4-mini"} {
		price, ok := service.Catalog[model]
		if !ok {
			t.Fatalf("model %s missing from catalog", model)
		}
		if price.Source != "openai" || price.Tier != "official-global" {
			t.Fatalf("%s selected %+v, want official-global openai", model, price)
		}
	}
}

func TestAcceptanceLoadDoesNotBlockAvailable(t *testing.T) {
	service := fixedService(t)
	service.Catalog = map[string]Price{"gpt-5": {Input: 10, Output: 20}}
	service.Loaded = true

	started := make(chan struct{})
	release := make(chan struct{})
	service.Fetch = func(url string) ([]byte, error) {
		if url == modelsDevURL {
			close(started)
			<-release
		}
		return []byte(`{"openai":{"models":{"gpt-5":{"id":"gpt-5","cost":{"input":10,"output":20}}}}}`), nil
	}

	done := make(chan error, 1)
	go func() {
		done <- service.Load(true)
	}()

	<-started
	availCh := make(chan bool, 1)
	go func() {
		availCh <- service.Available()
	}()

	select {
	case avail := <-availCh:
		if !avail {
			t.Fatal("Available() = false during refresh of populated catalog, want true")
		}
	case <-time.After(300 * time.Millisecond):
		close(release)
		<-done
		t.Fatal("Available() blocked while Load() performed network fetch")
	}

	close(release)
	if err := <-done; err != nil {
		t.Fatalf("Load failed: %v", err)
	}
}
