package main

import (
	"encoding/json/v2"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// requestsFile is the file in the raw store root with the requests and the
// throttles of the Master Vault client for each UTC day. The daily dates job
// reads it for progress.csv (ADR 0017).
const requestsFile = "requests.json"

// saveEvery is the longest time that a count stays unsaved.
const saveEvery = 30 * time.Second

// dayStat is the count of one day.
type dayStat struct {
	Requests  int `json:"requests"`
	Throttles int `json:"throttles"`
}

// requestStats counts the answers of Master Vault for each UTC day, and keeps
// them in a file in the raw store root.
type requestStats struct {
	mu    sync.Mutex
	path  string
	days  map[string]*dayStat
	saved time.Time
	now   func() time.Time
}

// openRequestStats reads the counts of the file. A file that is not there or
// not readable starts the counts again.
func openRequestStats(root string) *requestStats {
	s := &requestStats{
		path: filepath.Join(root, requestsFile),
		days: map[string]*dayStat{},
		now:  time.Now,
	}
	if days, err := readRequestStats(s.path); err == nil {
		s.days = days
	}
	return s
}

// readRequestStats reads the counts of a file. A missing file has none.
func readRequestStats(path string) (map[string]*dayStat, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]*dayStat{}, nil
	}
	if err != nil {
		return nil, err
	}
	days := map[string]*dayStat{}
	if err := json.Unmarshal(b, &days); err != nil {
		return nil, err
	}
	return days, nil
}

// add counts one answer.
func (s *requestStats) add(throttled bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	day := now.Format(time.DateOnly)
	d := s.days[day]
	if d == nil {
		d = &dayStat{}
		s.days[day] = d
	}
	d.Requests++
	if throttled {
		d.Throttles++
	}
	if now.Sub(s.saved) >= saveEvery || throttled {
		s.saveLocked(now)
	}
}

// saveLocked writes the file. A failed write is not an error of the crawl:
// the next count tries again.
func (s *requestStats) saveLocked(now time.Time) {
	b, err := json.Marshal(s.days)
	if err != nil {
		return
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return
	}
	s.saved = now
}
