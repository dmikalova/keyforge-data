package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
)

// pacerFile is the file of the pacer state in the raw store. All the crawl
// modes share it: Master Vault limits the client, not one crawl.
const pacerFile = "pacer.json"

// minPaceEnv sets the fastest pace of the client, for example "15s". The
// pacer never probes below it, also after a hold ends. On 2026-12-02 a
// pace of about 13 seconds got a block of 5 hours, so den sets 15s.
const minPaceEnv = "KFDATA_MIN_PACE"

// pacedClient returns a Master Vault client with the pacer state that the
// last run saved in the raw store root. The client saves the state again
// after each change of the pace.
func pacedClient(log *slog.Logger, root string) *mv.Client {
	c := mv.New(log)
	if s := os.Getenv(minPaceEnv); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 || d > c.Pacer.MaxPace {
			log.Warn("min pace not used", "env", minPaceEnv, "value", s, "err", err)
		} else {
			c.Pacer.MinPace = d
			log.Info("min pace", "pace", d)
		}
	}
	path := filepath.Join(root, pacerFile)
	if s, err := loadPacer(path); err != nil {
		log.Warn("pacer state not read, start at the start pace", "err", err)
	} else if s != nil {
		c.Pacer.Restore(*s)
		log.Info("pacer state restored", "pace", c.Pacer.Pace, "floor", c.Pacer.Floor(),
			"strikes", c.Pacer.Strikes())
	}
	c.Counted = openRequestStats(root).add
	c.Learned = func(s mv.PacerState) {
		if err := savePacer(path, s); err != nil {
			log.Warn("pacer state not saved", "err", err)
		}
	}
	return c
}

// loadPacer reads the pacer state. It returns nil when no state is saved.
func loadPacer(path string) (*mv.PacerState, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s mv.PacerState
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// savePacer writes the pacer state through a temporary file, so a crash
// never leaves half a file.
func savePacer(path string, s mv.PacerState) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
