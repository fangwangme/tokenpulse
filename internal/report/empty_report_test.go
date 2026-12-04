package report

import (
	"encoding/json"
	"testing"
	"time"
)

func TestEmptyReportSerializesEmptyLists(t *testing.T) {
	service, _, _ := newReport(t, time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local))
	result, err := service.Report(Params{Preset: "today", Agents: []string{"claude"}})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"days", "models"} {
		if string(decoded[field]) != "[]" {
			t.Errorf("%s = %s, want []", field, decoded[field])
		}
	}
}
