package crawl

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/dmikalova/keyforge-data/mv"
	"github.com/dmikalova/keyforge-data/raw"
)

// ReadSlices reads the given order slices before any plan, for example the
// gate slice of the registration dates (ADR 0017). The crawl c keeps the
// state, so a restart continues. A later run with more slices reads only the
// new ones. It stores the decks and the places as OrderSlices does.
func ReadSlices(
	ctx context.Context,
	log *slog.Logger,
	client *mv.Client,
	c *raw.Crawl,
	slices []OrderSlice,
	cfg OrderConfig,
) error {
	if cfg.MaxPages == 0 {
		cfg.MaxPages = MaxFeedPages
	}
	st := &OrderState{}
	if err := c.State(st); err != nil {
		return err
	}
	st.add(slices)
	dcfg := DecksConfig{
		MaxPages: cfg.MaxPages,
		Between:  cfg.Between,
		Write:    orderWriter(cfg),
	}
	if err := orderRound(ctx, log, client, c, st, dcfg); err != nil {
		return err
	}
	log.Info("slices done", "slices", len(st.Order), "decks", c.Manifest.Decks)
	return c.Checkpoint(st)
}

// add puts the slices that the state does not have at the end of its order.
func (st *OrderState) add(slices []OrderSlice) {
	if st.Slices == nil {
		st.Slices = map[string]*SliceState{}
	}
	for _, s := range slices {
		key := s.key()
		if st.Slices[key] != nil {
			continue
		}
		st.Order = append(st.Order, key)
		st.Slices[key] = s.state()
	}
}

// state returns the start state of the slice.
func (s OrderSlice) state() *SliceState {
	return &SliceState{
		Expansion: s.Expansion, Houses: s.Houses, Search: s.Search, Count: s.Count,
	}
}

// key is the key of the slice in OrderState: "<expansion>/<search>", and
// "/<houses>" after it for a slice with a house filter.
func (s OrderSlice) key() string {
	k := fmt.Sprintf("%d/%s", s.Expansion, s.Search)
	if len(s.Houses) > 0 {
		k += "/" + strings.Join(s.Houses, ",")
	}
	return k
}

// ParseSlices parses a comma-separated list of slice keys, for example
// "341/arch,435/tion".
func ParseSlices(list string) ([]OrderSlice, error) {
	if list == "" {
		return nil, nil
	}
	var out []OrderSlice
	for key := range strings.SplitSeq(list, ",") {
		exp, search, ok := strings.Cut(key, "/")
		n, err := strconv.Atoi(exp)
		if !ok || err != nil || search == "" {
			return nil, fmt.Errorf("slice %q: want <expansion>/<part of the name>", key)
		}
		out = append(out, OrderSlice{Expansion: n, Search: search})
	}
	return out, nil
}
