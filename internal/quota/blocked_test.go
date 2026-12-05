package quota

import (
	"reflect"
	"testing"

	"github.com/fangwangme/tokenpulse/internal/provider"
)

// Protects quota.md "Blocked windows".
func TestBlocked(t *testing.T) {
	period := func(hours int64) *int64 {
		ms := hours * 60 * 60 * 1000
		return &ms
	}
	w := func(family string, used float64, p *int64) provider.RateWindow {
		return provider.RateWindow{Label: "w", Family: family, UsedPercent: used, PeriodMs: p}
	}
	cases := []struct {
		name    string
		windows []provider.RateWindow
		want    []bool
	}{
		{"exhausted weekly blocks 5h with quota left",
			[]provider.RateWindow{w("", 40, period(5)), w("", 100, period(168))},
			[]bool{true, false}},
		{"exhausted monthly blocks weekly and 5h",
			[]provider.RateWindow{w("", 10, period(5)), w("", 60, period(168)), w("", 100, period(720))},
			[]bool{true, true, false}},
		{"exhausted 5h under exhausted weekly is not blocked",
			[]provider.RateWindow{w("", 100, period(5)), w("", 100, period(168))},
			[]bool{false, false}},
		{"exhausted 5h blocks nothing",
			[]provider.RateWindow{w("", 100, period(5)), w("", 70, period(168))},
			[]bool{false, false}},
		{"equal period does not block",
			[]provider.RateWindow{w("", 100, period(168)), w("Sonnet", 100, period(168)), w("", 30, period(168))},
			[]bool{false, false, false}},
		{"unknown period neither blocks nor is blocked",
			[]provider.RateWindow{w("", 100, nil), w("", 20, period(5)), w("", 20, nil), w("", 100, period(168))},
			[]bool{false, true, false, false}},
		{"other family is not affected",
			[]provider.RateWindow{w("Gemini", 30, period(5)), w("Gemini", 100, period(168)), w("Claude", 30, period(5)), w("Claude", 50, period(168))},
			[]bool{true, false, false, false}},
		{"family-less exhausted weekly does not reach a family group",
			[]provider.RateWindow{w("", 100, period(168)), w("Opus", 20, period(5))},
			[]bool{false, false}},
		{"weekly rounding to 100 blocks 5h",
			[]provider.RateWindow{w("", 40, period(5)), w("", 99.8796, period(168))},
			[]bool{true, false}},
		{"weekly at the rounding boundary blocks 5h",
			[]provider.RateWindow{w("", 40, period(5)), w("", 99.5, period(168))},
			[]bool{true, false}},
		{"weekly below the rounding boundary blocks nothing",
			[]provider.RateWindow{w("", 40, period(5)), w("", 99.4, period(168))},
			[]bool{false, false}},
		{"window at the rounding boundary is not blocked",
			[]provider.RateWindow{w("", 99.6, period(5)), w("", 100, period(168))},
			[]bool{false, false}},
	}
	for _, tc := range cases {
		if got := Blocked(tc.windows); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: Blocked = %v, want %v", tc.name, got, tc.want)
		}
	}
}
