package main

import (
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/dmikalova/keyforge-data/mv"
)

// TestPacedClientRestoresSavedState checks that a new client starts at the
// pace that the last run saved, and with no file at the start pace.
func TestPacedClientRestoresSavedState(t *testing.T) {
	root := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if c := pacedClient(log, root); c.Pacer.Pace != mv.NewPacer().Pace {
		t.Errorf("pace with no file = %s, want the start pace", c.Pacer.Pace)
	}
	c := pacedClient(log, root)
	want := mv.PacerState{
		Pace: 17 * time.Second, Floor: 16 * time.Second, Strikes: 3,
		FloorUntil:   time.Now().Add(time.Hour).UTC().Round(time.Second),
		LastThrottle: time.Now().UTC().Round(time.Second),
	}
	c.Learned(want)
	got := pacedClient(log, root).Pacer.State()
	if got.Pace != want.Pace || got.Strikes != 3 || !got.FloorUntil.Equal(want.FloorUntil) {
		t.Errorf("restored %+v, want %+v", got, want)
	}
}

// TestPacedClientMinPace checks that KFDATA_MIN_PACE keeps a saved pace
// and an ended hold from going below it.
func TestPacedClientMinPace(t *testing.T) {
	root := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	pacedClient(log, root).Learned(mv.PacerState{
		Pace: 5 * time.Second, Floor: 4 * time.Second,
		FloorUntil: time.Now().Add(-time.Hour), Strikes: 1,
	})
	t.Setenv(minPaceEnv, "15s")
	c := pacedClient(log, root)
	if c.Pacer.Pace != 15*time.Second || c.Pacer.Floor() != 15*time.Second {
		t.Errorf("pace %s floor %s, want 15s and 15s", c.Pacer.Pace, c.Pacer.Floor())
	}
	for range 200 {
		c.Pacer.Succeeded()
	}
	if c.Pacer.Pace != 15*time.Second {
		t.Errorf("pace after a probe = %s, want 15s", c.Pacer.Pace)
	}
}
