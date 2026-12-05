package scan

import (
	"errors"
	"testing"
	"time"

	"github.com/fangwangme/tokenpulse/internal/provider"
	"github.com/fangwangme/tokenpulse/internal/usage"
)

type failingParser struct{}

func (failingParser) Name() string                           { return "broken" }
func (failingParser) ParserVersion() string                  { return "broken-v1" }
func (failingParser) SessionPaths() []string                 { return nil }
func (failingParser) IncrementalMode() usage.IncrementalMode { return usage.UpsertMessages }
func (failingParser) Parse(*time.Time) ([]provider.UnifiedMessage, error) {
	return nil, errors.New("corrupt source database")
}

func TestAcceptanceAllFailingSourcesReturnErrorWithoutAdvancingScannedAt(t *testing.T) {
	scanner := testScanner(t)
	scanner.testParsers = []usage.Parser{failingParser{}}

	err := scanner.Run(Options{})
	if err == nil {
		t.Fatal("expected error when all parsers fail, got nil")
	}
	scannedAt, err := scanner.Report.ScannedAtValue()
	if err != nil {
		t.Fatal(err)
	}
	if scannedAt != 0 {
		t.Fatalf("scanned_at advanced to %d after all-failing scan, want 0", scannedAt)
	}
}
