package raw

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// CompactOptions are the settings of Store.Compact.
type CompactOptions struct {
	// Settle is the time since the last update of a crawl after which the
	// compaction can rewrite it. A crawl that is done is settled at once. The
	// crawler keeps the manifest and the open shard of a crawl that it
	// writes, so the compaction leaves a younger crawl alone.
	Settle time.Duration
	// Now is the time of the run. The zero value is the current time.
	Now time.Time
	// DryRun counts what the compaction would do and writes nothing.
	DryRun bool
	// Log gets the progress. It can be nil.
	Log *slog.Logger
}

// CompactStats are the numbers of one compaction.
type CompactStats struct {
	Crawls        int   // crawls in the store
	Settled       int   // crawls that the compaction can rewrite
	Rewritten     int   // crawls that it rewrote
	Records       int   // deck records before
	Kept          int   // deck records after
	Repeats       int   // records removed because the deck object repeats
	Dumps         int   // dump records removed because the deck has a Master Vault record
	Patched       int   // kept records that got the accolades or prophecy order of a removed one
	PlacesRows    int   // rows that the places logs have after the run
	BytesBefore   int64 // the bytes of the shards and the places files before
	BytesAfter    int64 // the same after (DryRun: 0)
	DecksWithMore int   // decks with more than one stored object after the run
}

// recKey is the place of a record in the store: the crawl, the shard file
// and the line.
type recKey struct {
	crawl, file, line int32
}

// entry is what the first pass keeps of a record.
type entry struct {
	id      [16]byte
	hash    [16]byte
	fetched int64
	recKey
	loc                 uint8
	dump, acc, prophecy bool
}

// compactCrawl is one crawl of the compaction.
type compactCrawl struct {
	id       string
	dir      string
	manifest Manifest
	settled  bool
	files    []string // the shard file names, sorted
	// lock is the exclusive lock of a settled crawl (lockCrawl).
	lock *os.File
}

// release unlocks the crawl.
func (c *compactCrawl) release() {
	if c.lock != nil {
		_ = c.lock.Close()
		c.lock = nil
	}
}

// patch is the metadata that a kept record takes from the repeats that the
// compaction removes.
type patch struct {
	accolades []string
	prophecy  []string
	sorts     []int
}

// Compact removes what the amendment of 2026-12-31 in ADR 0002 lets it
// remove, in the crawls that are settled:
//
//   - A record with the same deck object, byte for byte, as the record of the
//     same deck and language before it. The record that stays is the newest
//     of the run, so the newest fetch of a deck stays as it is. The
//     accolades and the prophecy order of a removed record go to it, if it
//     has none.
//   - A dump record of a deck that has a Master Vault record.
//
// A removed record gives a row to the places log of its crawl with its fetch
// time and its feed place (Place.Removed). The compaction also folds the
// rows of feed-order.jsonl and the order rows into the places log. A deck
// object that differs from the one before it stays, so the history stays.
//
// The places log is written before the shards, and a reader that reads the
// records before the places never misses a fetch time or a place.
func (s *Store) Compact(opt CompactOptions) (CompactStats, error) {
	var st CompactStats
	if opt.Now.IsZero() {
		opt.Now = time.Now()
	}
	crawls, err := s.compactCrawls(opt)
	if err != nil {
		return st, err
	}
	defer func() {
		for _, c := range crawls {
			c.release()
		}
	}()
	st.Crawls = len(crawls)
	for _, c := range crawls {
		if c.settled {
			st.Settled++
		}
		b, err := crawlBytes(c)
		if err != nil {
			return st, err
		}
		st.BytesBefore += b
	}
	entries, err := readEntries(crawls, opt.Log)
	if err != nil {
		return st, err
	}
	st.Records = len(entries)
	remove, patches, st := decide(crawls, entries, st)
	if opt.Log != nil {
		opt.Log.Info("compaction plan", "records", st.Records, "repeats", st.Repeats,
			"dumps", st.Dumps, "patched", st.Patched)
	}
	st.Kept = st.Records - st.Repeats - st.Dumps
	if opt.DryRun {
		return st, nil
	}
	patchData, err := readPatches(crawls, patches)
	if err != nil {
		return st, err
	}
	// First the shards that take data from a removed record, with nothing
	// removed: a run that stops later still has the records that give the
	// data.
	if err := applyPatches(crawls, patches, patchData); err != nil {
		return st, err
	}
	for ci, c := range crawls {
		if !c.settled {
			continue
		}
		rewrote, rows, err := rewriteCrawl(int32(ci), c, remove, patchData)
		if err != nil {
			return st, fmt.Errorf("raw: compact %s: %w", c.id, err)
		}
		st.PlacesRows += rows
		if rewrote {
			st.Rewritten++
		}
	}
	for _, c := range crawls {
		b, err := crawlBytes(c)
		if err != nil {
			return st, err
		}
		st.BytesAfter += b
	}
	return st, nil
}

// compactCrawls returns the crawls of the store in name order.
func (s *Store) compactCrawls(opt CompactOptions) ([]*compactCrawl, error) {
	ids, err := s.Crawls()
	if err != nil {
		return nil, err
	}
	slices.Sort(ids)
	var out []*compactCrawl
	for _, id := range ids {
		c, err := openCompactCrawl(filepath.Join(s.Root, "crawls", id), id, opt)
		if err != nil {
			for _, o := range out {
				o.release()
			}
			return nil, err
		}
		if c == nil {
			continue
		}
		dir := c.dir
		entries, err := os.ReadDir(filepath.Join(dir, "decks"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		names := map[string]bool{}
		for _, e := range entries {
			names[e.Name()] = true
		}
		for n := range names {
			if strings.HasSuffix(n, ".jsonl.zst") || strings.HasSuffix(n, ".jsonl") &&
				// A crash between the compression and the remove of the open
				// shard leaves both files: the closed shard has the records.
				!names[n+".zst"] {
				c.files = append(c.files, n)
			}
		}
		slices.Sort(c.files)
		out = append(out, c)
	}
	return out, nil
}

// openCompactCrawl reads the manifest of a crawl. A crawl that looks settled
// is locked exclusively: if a crawler holds the crawl, it is not settled.
// It returns nil for a directory without a manifest.
func openCompactCrawl(dir, id string, opt CompactOptions) (*compactCrawl, error) {
	read := func() (*compactCrawl, error) {
		b, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		c := &compactCrawl{id: id, dir: dir}
		if err := json.Unmarshal(b, &c.manifest); err != nil {
			return nil, fmt.Errorf("raw: decode manifest of %s: %w", id, err)
		}
		c.settled = c.manifest.Done || opt.Now.Sub(c.manifest.Updated) >= opt.Settle
		return c, nil
	}
	c, err := read()
	if err != nil || c == nil || !c.settled {
		return c, err
	}
	lock, err := lockCrawl(dir, true, false)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if errLocked(err) {
		c.settled = false
		return c, nil
	}
	if err != nil {
		return nil, err
	}
	// The crawler can have written the crawl before the lock.
	if c, err = read(); err != nil || c == nil || !c.settled {
		_ = lock.Close()
		return c, err
	}
	c.lock = lock
	return c, nil
}

// crawlBytes returns the bytes of the shards and the places files of a crawl.
func crawlBytes(c *compactCrawl) (int64, error) {
	var n int64
	add := func(path string) error {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		n += info.Size()
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(c.dir, "decks"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return 0, err
	}
	for _, e := range entries {
		if err := add(filepath.Join(c.dir, "decks", e.Name())); err != nil {
			return 0, err
		}
	}
	for _, f := range []string{PlacesFile, LegacyPlacesFile} {
		if err := add(filepath.Join(c.dir, f)); err != nil {
			return 0, err
		}
	}
	order, err := filepath.Glob(filepath.Join(c.dir, LegacyOrderDir, "*.jsonl"))
	if err != nil {
		return 0, err
	}
	for _, f := range order {
		if err := add(f); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// eachLine calls fn with each line of a shard file, with its number from 0.
// The slice is valid until fn returns. A partial last line of an open shard
// is skipped.
func eachLine(path string, fn func(no int, line []byte) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var r io.Reader = f
	if strings.HasSuffix(path, ".zst") {
		dec, err := zstd.NewReader(f)
		if err != nil {
			return err
		}
		defer dec.Close()
		r = dec
	}
	br := bufio.NewReaderSize(r, 1<<20)
	for no := 0; ; no++ {
		line, err := br.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return nil // a line without the newline is a partial line
		}
		if err != nil {
			return err
		}
		if err := fn(no, bytes.TrimSuffix(line, []byte("\n"))); err != nil {
			return err
		}
	}
}

// errStopLines stops eachLine before the end of a shard.
var errStopLines = errors.New("raw: stop")

// lineRecord is the part of a record line that the compaction reads.
type lineRecord struct {
	Fetched    time.Time      `json:"fetched"`
	Locale     string         `json:"locale"`
	Source     string         `json:"source"`
	Deck       jsontext.Value `json:"deck"`
	Accolades  []string       `json:"accolades"`
	Prophecies []string       `json:"prophecies"`
	Feed       *FeedPos       `json:"feed"`
}

func deckID(deck jsontext.Value) (string, error) {
	var d struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(deck, &d); err != nil {
		return "", err
	}
	return d.ID, nil
}

func idKey(id string) [16]byte {
	sum := sha256.Sum256([]byte(strings.ToLower(id)))
	return [16]byte(sum[:16])
}

// readEntries is the first pass: one entry for each record line.
func readEntries(crawls []*compactCrawl, log *slog.Logger) ([]entry, error) {
	var out []entry
	locales := map[string]uint8{}
	for ci, c := range crawls {
		for fi, name := range c.files {
			path := filepath.Join(c.dir, "decks", name)
			// The crawler can have written lines of the open shard of its crawl
			// that the manifest does not count yet, and a restart cuts them. They
			// are not records until the manifest counts them.
			limit := -1
			if !c.settled && strings.HasSuffix(name, ".jsonl") {
				limit = c.manifest.Open
			}
			err := eachLine(path, func(no int, line []byte) error {
				if limit >= 0 && no >= limit {
					return errStopLines
				}
				e, err := parseEntry(line, locales)
				if err != nil {
					return fmt.Errorf("%s line %d: %w", path, no+1, err)
				}
				e.recKey = recKey{int32(ci), int32(fi), int32(no)}
				out = append(out, e)
				return nil
			})
			if err != nil && !errors.Is(err, errStopLines) {
				return nil, err
			}
		}
		if log != nil {
			log.Info("compaction read", "crawl", c.id, "records", len(out))
		}
	}
	return out, nil
}

// parseEntry reads what the first pass keeps of a record line.
func parseEntry(line []byte, locales map[string]uint8) (entry, error) {
	var rec lineRecord
	if err := json.Unmarshal(line, &rec); err != nil {
		return entry{}, err
	}
	id, err := deckID(rec.Deck)
	if err != nil {
		return entry{}, err
	}
	loc, ok := locales[rec.Locale]
	if !ok {
		if len(locales) >= 255 {
			return entry{}, errors.New("raw: more than 255 locales")
		}
		loc = uint8(len(locales))
		locales[rec.Locale] = loc
	}
	h := sha256.Sum256(rec.Deck)
	return entry{
		id: idKey(id), hash: [16]byte(h[:16]), fetched: rec.Fetched.UnixNano(), loc: loc,
		dump: rec.Source == SourceDump, acc: len(rec.Accolades) > 0,
		prophecy: len(rec.Prophecies) > 0,
	}, nil
}

func cmpKey(a, b recKey) int {
	if a.crawl != b.crawl {
		return int(a.crawl - b.crawl)
	}
	if a.file != b.file {
		return int(a.file - b.file)
	}
	return int(a.line - b.line)
}

// patchFrom names the records that give a kept record the accolades or the
// prophecy order that it lacks.
type patchFrom struct {
	acc, prophecy       recKey
	hasAcc, hasProphecy bool
}

// planner collects what decide finds.
type planner struct {
	crawls  []*compactCrawl
	remove  map[recKey]bool
	patches map[recKey]patchFrom
	st      *CompactStats
}

func (p *planner) settled(e entry) bool { return p.crawls[e.crawl].settled }

func compareEntries(a, b entry) int {
	if c := bytes.Compare(a.id[:], b.id[:]); c != 0 {
		return c
	}
	if a.dump != b.dump {
		if a.dump {
			return 1
		}
		return -1
	}
	if a.loc != b.loc {
		return int(a.loc) - int(b.loc)
	}
	if a.fetched != b.fetched {
		if a.fetched < b.fetched {
			return -1
		}
		return 1
	}
	return cmpKey(a.recKey, b.recKey)
}

// decide returns the records to remove and the patches to make, and counts
// them in st.
func decide(
	crawls []*compactCrawl,
	entries []entry,
	st CompactStats,
) (map[recKey]bool, map[recKey]patchFrom, CompactStats) {
	slices.SortFunc(entries, compareEntries)
	p := &planner{
		crawls: crawls, remove: map[recKey]bool{}, patches: map[recKey]patchFrom{}, st: &st,
	}
	for i := 0; i < len(entries); {
		j := i
		for j < len(entries) && entries[j].id == entries[i].id {
			j++
		}
		p.deck(entries[i:j])
		i = j
	}
	st.Patched = len(p.patches)
	return p.remove, p.patches, st
}

// deck plans the records of one deck. The non-dump records come first.
func (p *planner) deck(deck []entry) {
	n := 0
	for n < len(deck) && !deck[n].dump {
		n++
	}
	if n > 0 {
		for _, e := range deck[n:] {
			if p.settled(e) {
				p.remove[e.recKey] = true
				p.st.Dumps++
			}
		}
	}
	// A run is records of one language with one deck object, next to each
	// other in the time order.
	for a := 0; a < n; {
		b := a + 1
		for b < n && deck[b].loc == deck[a].loc && deck[b].hash == deck[a].hash {
			b++
		}
		p.run(deck[a:b])
		a = b
	}
}

// run plans a run of records with one deck object. The last record stays.
func (p *planner) run(run []entry) {
	rep := run[len(run)-1]
	removed := 0
	for _, e := range run[:len(run)-1] {
		if !p.settled(e) {
			continue
		}
		// The kept record takes the metadata of a removed one, if it is in a
		// crawl that the compaction rewrites.
		if !p.settled(rep) && (e.acc && !rep.acc || e.prophecy && !rep.prophecy) {
			continue
		}
		p.remove[e.recKey] = true
		removed++
	}
	p.st.Repeats += removed
	if removed == 0 || !p.settled(rep) {
		return
	}
	var from patchFrom
	for _, e := range slices.Backward(run[:len(run)-1]) {
		if !rep.acc && e.acc && !from.hasAcc {
			from.acc, from.hasAcc = e.recKey, true
		}
		if !rep.prophecy && e.prophecy && !from.hasProphecy {
			from.prophecy, from.hasProphecy = e.recKey, true
		}
	}
	if from.hasAcc || from.hasProphecy {
		p.patches[rep.recKey] = from
	}
}

// readPatches reads the metadata of the records that give it.
func readPatches(crawls []*compactCrawl, from map[recKey]patchFrom) (map[recKey]patch, error) {
	out := map[recKey]patch{}
	// wanted maps a source record to the kept records that take from it.
	type want struct {
		rep       recKey
		acc, prop bool
	}
	wanted := map[recKey][]want{}
	for rep, p := range from {
		if p.hasAcc {
			wanted[p.acc] = append(wanted[p.acc], want{rep: rep, acc: true})
		}
		if p.hasProphecy {
			wanted[p.prophecy] = append(wanted[p.prophecy], want{rep: rep, prop: true})
		}
	}
	type shardKey struct{ crawl, file int32 }
	byShard := map[shardKey]bool{}
	for k := range wanted {
		byShard[shardKey{k.crawl, k.file}] = true
	}
	for sk := range byShard {
		c := crawls[sk.crawl]
		path := filepath.Join(c.dir, "decks", c.files[sk.file])
		err := eachLine(path, func(no int, line []byte) error {
			ws := wanted[recKey{sk.crawl, sk.file, int32(no)}]
			if len(ws) == 0 {
				return nil
			}
			var rec Record
			if err := json.Unmarshal(line, &rec); err != nil {
				return err
			}
			for _, w := range ws {
				p := out[w.rep]
				if w.acc {
					p.accolades = rec.Accolades
				}
				if w.prop {
					p.prophecy, p.sorts = rec.Prophecies, rec.ProphecySorts
				}
				out[w.rep] = p
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// rewriteCrawl rewrites the shards of a settled crawl without the removed
// records, and writes its places log. It returns whether it changed the
// crawl, and the number of rows of the places log.
func rewriteCrawl(
	ci int32,
	c *compactCrawl,
	remove map[recKey]bool,
	patches map[recKey]patch,
) (bool, int, error) {
	rows, err := existingPlaces(c.dir)
	if err != nil {
		return false, 0, err
	}
	legacy := fileExists(filepath.Join(c.dir, LegacyPlacesFile)) || hasOrderFiles(c.dir)
	// The removed records give the rows. Read them before anything changes.
	removedRows, changed, err := readRemoved(ci, c, remove, patches)
	if err != nil {
		return false, 0, err
	}
	rows = dedupePlaces(append(rows, removedRows...))
	if len(changed) == 0 && !legacy {
		return false, len(rows), nil
	}
	if err := writePlaces(c.dir, rows); err != nil {
		return false, 0, err
	}
	for fi := range c.files {
		if !changed[int32(fi)] {
			continue
		}
		if err := rewriteShard(ci, int32(fi), c, remove, patches); err != nil {
			return false, 0, err
		}
	}
	if len(changed) > 0 {
		m, err := syncManifest(c)
		if err != nil {
			return false, 0, err
		}
		if err := writeJSONAtomic(filepath.Join(c.dir, "manifest.json"), m); err != nil {
			return false, 0, err
		}
	}
	// The places log has the rows of the older files now.
	return true, len(rows), dropLegacyPlaces(c.dir)
}

// readRemoved returns the places log rows of the removed records of a crawl,
// and the shards that change.
func readRemoved(
	ci int32,
	c *compactCrawl,
	remove map[recKey]bool,
	patches map[recKey]patch,
) ([]Place, map[int32]bool, error) {
	var rows []Place
	changed := map[int32]bool{}
	for fi, name := range c.files {
		path := filepath.Join(c.dir, "decks", name)
		err := eachLine(path, func(no int, line []byte) error {
			k := recKey{ci, int32(fi), int32(no)}
			_, patched := patches[k]
			if !remove[k] && !patched {
				return nil
			}
			changed[int32(fi)] = true
			if !remove[k] {
				return nil
			}
			row, err := removedRow(line)
			rows = append(rows, row)
			return err
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return rows, changed, nil
}

// removedRow returns the places log row of a record line.
func removedRow(line []byte) (Place, error) {
	var rec Record
	if err := json.Unmarshal(line, &rec); err != nil {
		return Place{}, err
	}
	id, err := deckID(rec.Deck)
	if err != nil {
		return Place{}, err
	}
	p := Place{Deck: id, Fetched: rec.Fetched, Removed: true}
	if rec.Feed != nil {
		p.Feed = *rec.Feed
	}
	return p, nil
}

// dropLegacyPlaces removes feed-order.jsonl and the order rows of a crawl.
func dropLegacyPlaces(dir string) error {
	if err := os.Remove(filepath.Join(dir, LegacyPlacesFile)); err != nil &&
		!errors.Is(err, fs.ErrNotExist) {
		return err
	}
	order, err := filepath.Glob(filepath.Join(dir, LegacyOrderDir, "*.jsonl"))
	if err != nil {
		return err
	}
	for _, f := range order {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	_ = os.Remove(filepath.Join(dir, LegacyOrderDir))
	return nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func hasOrderFiles(dir string) bool {
	f, _ := filepath.Glob(filepath.Join(dir, LegacyOrderDir, "*.jsonl"))
	return len(f) > 0
}

// existingPlaces returns every row that a crawl has now.
func existingPlaces(dir string) ([]Place, error) {
	var rows []Place
	for p, err := range ReadPlaces(dir) {
		if err != nil {
			return nil, err
		}
		rows = append(rows, p)
	}
	return rows, nil
}

// dedupePlaces drops a row that is the same as a row before it, so a run
// that stopped and started again does not double the rows.
func dedupePlaces(rows []Place) []Place {
	seen := make(map[string]bool, len(rows))
	out := rows[:0]
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			out = append(out, r)
			continue
		}
		if seen[string(b)] {
			continue
		}
		seen[string(b)] = true
		out = append(out, r)
	}
	return out
}

// rewriteShard writes a shard file without the removed records. An open
// shard of a crawl that the compaction rewrites becomes a closed shard.
// It returns the number of records that it removed.
func rewriteShard(
	ci, fi int32,
	c *compactCrawl,
	remove map[recKey]bool,
	patches map[recKey]patch,
) error {
	name := c.files[fi]
	path := filepath.Join(c.dir, "decks", name)
	// The patch pass (remove is nil) keeps the name and the format of an open
	// shard, so the manifest stays right. The removal pass closes it.
	dst := path
	closed := strings.HasSuffix(name, ".zst")
	if !closed && remove != nil {
		dst, closed = path+".zst", true
	}
	if dst != path && fileExists(dst) {
		return fmt.Errorf("raw: %s is in the way of %s", dst, path)
	}
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	var w io.Writer = out
	var enc *zstd.Encoder
	if closed {
		enc, err = zstd.NewWriter(out, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
		if err != nil {
			_ = out.Close()
			return err
		}
		w = enc
	}
	err = eachLine(path, func(no int, line []byte) error {
		k := recKey{ci, fi, int32(no)}
		if remove[k] {
			return nil
		}
		if p, ok := patches[k]; ok {
			var err error
			if line, err = applyPatch(line, p); err != nil {
				return err
			}
		}
		if _, err := w.Write(line); err != nil {
			return err
		}
		_, err := io.WriteString(w, "\n")
		return err
	})
	if err == nil && enc != nil {
		err = enc.Close()
	}
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	if dst != path {
		c.files[fi] = name + ".zst"
		return os.Remove(path)
	}
	return nil
}

// applyPatch returns the record line with the metadata that it lacks.
func applyPatch(line []byte, p patch) ([]byte, error) {
	var rec Record
	if err := json.Unmarshal(line, &rec); err != nil {
		return nil, err
	}
	if len(rec.Accolades) == 0 && p.accolades != nil {
		rec.Accolades = p.accolades
	}
	if len(rec.Prophecies) == 0 && p.prophecy != nil {
		rec.Prophecies, rec.ProphecySorts = p.prophecy, p.sorts
	}
	return json.Marshal(rec)
}

// syncManifest returns the manifest of a crawl after the rewrite: the shards
// that the directory has, with the records in each.
func syncManifest(c *compactCrawl) (Manifest, error) {
	m := c.manifest
	entries, err := os.ReadDir(filepath.Join(c.dir, "decks"))
	if err != nil {
		return m, err
	}
	var names []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".jsonl.zst") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	m.Shards = m.Shards[:0]
	m.Decks = 0
	for _, n := range names {
		count := 0
		err := eachLine(filepath.Join(c.dir, "decks", n), func(int, []byte) error {
			count++
			return nil
		})
		if err != nil {
			return m, err
		}
		m.Shards = append(m.Shards, Shard{Name: n, Decks: count})
		m.Decks += count
	}
	m.Open = 0
	open, err := filepath.Glob(filepath.Join(c.dir, "decks", "*.jsonl"))
	if err != nil {
		return m, err
	}
	for _, f := range open {
		err := eachLine(f, func(int, []byte) error {
			m.Open++
			m.Decks++
			return nil
		})
		if err != nil {
			return m, err
		}
	}
	return m, nil
}

// applyPatches rewrites each shard that has a kept record with a patch, and
// removes nothing.
func applyPatches(
	crawls []*compactCrawl,
	from map[recKey]patchFrom,
	data map[recKey]patch,
) error {
	type shardKey struct{ crawl, file int32 }
	shards := map[shardKey]bool{}
	for k := range from {
		shards[shardKey{k.crawl, k.file}] = true
	}
	for sk := range shards {
		err := rewriteShard(sk.crawl, sk.file, crawls[sk.crawl], nil, data)
		if err != nil {
			return fmt.Errorf("raw: patch %s: %w", crawls[sk.crawl].id, err)
		}
	}
	return nil
}
