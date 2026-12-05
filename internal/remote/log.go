package remote

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const logRetentionDays = 14

type rotatingLog struct {
	mu   sync.Mutex
	dir  string
	date string
	file *os.File
}

func newRotatingLog(dir string) *rotatingLog {
	w := &rotatingLog{dir: dir}
	w.open(time.Now())
	return w
}

func (w *rotatingLog) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	if w.file == nil || w.date != today {
		w.open(time.Now())
	}
	if w.file == nil {
		return len(data), nil
	}
	return w.file.Write(data)
}

func (w *rotatingLog) open(now time.Time) {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	_ = os.MkdirAll(w.dir, 0o755)
	date := now.Format("2006-01-02")
	file, err := os.OpenFile(filepath.Join(w.dir, "tokenpulse-"+date+".log"),
		os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		w.file = file
		w.date = date
	}
	w.prune(now)
}

func (w *rotatingLog) prune(now time.Time) {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return
	}
	cutoff := now.AddDate(0, 0, -logRetentionDays)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "tokenpulse-") || !strings.HasSuffix(name, ".log") {
			continue
		}
		date := strings.TrimSuffix(strings.TrimPrefix(name, "tokenpulse-"), ".log")
		parsed, err := time.ParseInLocation("2006-01-02", date, time.Local)
		if err != nil || !parsed.Before(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(w.dir, name))
	}
}

func (w *rotatingLog) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}
