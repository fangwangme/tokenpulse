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

func TestEmptyDetailSerializesEmptyLists(t *testing.T) {
	service, _, _ := newReport(t, time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local))

	day, err := service.Day("2026-12-04", []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(day)
	if err != nil {
		t.Fatal(err)
	}
	var dayFields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &dayFields); err != nil {
		t.Fatal(err)
	}
	if string(dayFields["agents"]) != "[]" {
		t.Errorf("agents = %s, want []", dayFields["agents"])
	}

	model, err := service.Model("claude-sonnet-4-5", "2026-12-01", "2026-12-04", []string{"claude"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err = json.Marshal(model)
	if err != nil {
		t.Fatal(err)
	}
	var modelFields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &modelFields); err != nil {
		t.Fatal(err)
	}
	if string(modelFields["agents"]) != "[]" {
		t.Errorf("agents = %s, want []", modelFields["agents"])
	}
	if len(modelFields["perDay"]) == 0 || modelFields["perDay"][0] != '[' {
		t.Errorf("perDay = %s, want array", modelFields["perDay"])
	}
}
