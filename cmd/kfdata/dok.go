package main

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/dmikalova/keyforge-data/crawl"
	"github.com/dmikalova/keyforge-data/dok"
	"github.com/dmikalova/keyforge-data/raw"
)

// defaultDoK is the file that `dok import` made from the export of
// 2026-12-30. It is outside raw/mv: the copy of the raw store does not
// touch it.
const defaultDoK = "gs://mklv-keyforge-cards/raw/dok/decks-20261230.tsv.zst"

// dokCmd imports the export of Decks of KeyForge, and compares its order
// with a Master Vault slice (ADR 0017).
func dokCmd(
	ctx context.Context,
	log *slog.Logger,
	store *raw.Store,
	args []string,
	stdout io.Writer,
) error {
	const use = "usage: dok import -zip file [-out file|gs://...] | dok check -slice 341/arch"
	if len(args) == 0 {
		return errors.New(use)
	}
	switch args[0] {
	case "import":
		return dokImport(ctx, log, args[1:])
	case "check":
		return dokCheck(ctx, store, args[1:], stdout)
	default:
		return errors.New(use)
	}
}

func dokImport(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("dok import", flag.ContinueOnError)
	path := fs.String("zip", "", "the data export of Decks of KeyForge")
	out := fs.String("out", defaultDoK, "file or gs:// URL to write")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *path == "" {
		return errors.New("dok import needs -zip")
	}
	z, err := zip.OpenReader(*path)
	if err != nil {
		return err
	}
	defer func() { _ = z.Close() }()
	decks, err := dok.ReadExport(&z.Reader)
	if err != nil {
		return err
	}
	dated := 0
	for _, d := range decks {
		if !d.Imported.IsZero() {
			dated++
		}
	}
	var buf bytes.Buffer
	if err := dok.Write(&buf, decks); err != nil {
		return err
	}
	if err := writeObject(ctx, *out, buf.Bytes()); err != nil {
		return err
	}
	log.Info("dok import", "decks", len(decks), "dated", dated, "bytes", buf.Len(), "out", *out)
	return nil
}

func writeObject(ctx context.Context, out string, b []byte) error {
	return writeObjectType(ctx, out, b, "application/zstd")
}

// writeObjectType writes a file or a gs:// object with a content type.
func writeObjectType(ctx context.Context, out string, b []byte, typ string) error {
	bucket, name, ok := splitObject(out)
	if !ok {
		return os.WriteFile(out, b, 0o600)
	}
	sink, err := openGCSSink(ctx, bucket)
	if err != nil {
		return err
	}
	_, err = sink.put(ctx, name, b, typ, "no-cache", false)
	return err
}

func readObject(ctx context.Context, src string) ([]byte, error) {
	bucket, name, ok := splitObject(src)
	if !ok {
		return os.ReadFile(src)
	}
	sink, err := openGCSSink(ctx, bucket)
	if err != nil {
		return nil, err
	}
	return sink.get(ctx, name)
}

// splitObject splits a gs:// URL. It reports false for a file path.
func splitObject(url string) (bucket, name string, ok bool) {
	rest, ok := strings.CutPrefix(url, "gs://")
	if !ok {
		return "", "", false
	}
	bucket, name, _ = strings.Cut(rest, "/")
	return bucket, name, true
}

// dokCheck compares the order of one slice with the DoK order. It splits
// the decks into those without a DoK date, which the gate is about, and
// those with one.
func dokCheck(ctx context.Context, store *raw.Store, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("dok check", flag.ContinueOnError)
	src := fs.String("dok", defaultDoK, "file or gs:// URL of the imported decks")
	id := fs.String("crawl", "slices", "crawl ID of the slice")
	key := fs.String("slice", "", "the slice, for example 341/arch")
	if err := fs.Parse(args); err != nil {
		return err
	}
	list, err := crawl.ParseSlices(*key)
	if err != nil {
		return err
	}
	if len(list) != 1 {
		return errors.New("dok check needs one -slice")
	}
	order, err := crawl.SliceOrder(store, *id, list[0])
	if err != nil {
		return err
	}
	b, err := readObject(ctx, *src)
	if err != nil {
		return err
	}
	want := make(map[string]dok.Deck, len(order))
	for _, id := range order {
		want[id] = dok.Deck{}
	}
	for d, err := range dok.Read(bytes.NewReader(b)) {
		if err != nil {
			return err
		}
		if _, ok := want[d.ID]; ok {
			want[d.ID] = d
		}
	}
	printOrders(stdout, *key, order, want)
	return nil
}

func printOrders(w io.Writer, key string, order []string, decks map[string]dok.Deck) {
	var all, undated, dated []int64
	for _, id := range order {
		d := decks[id]
		switch {
		case d.Seq == 0:
			continue
		case d.Imported.IsZero():
			undated = append(undated, d.Seq)
		default:
			dated = append(dated, d.Seq)
		}
		all = append(all, d.Seq)
	}
	_, _ = fmt.Fprintf(
		w,
		"slice %s: %d decks, %d not in DoK\n",
		key,
		len(order),
		len(order)-len(all),
	)
	for _, p := range []struct {
		name string
		seqs []int64
	}{{"all", all}, {"undated", undated}, {"dated", dated}} {
		o := dok.Compare(p.seqs)
		verdict := "fail"
		if o.Pass() {
			verdict = "pass"
		}
		_, _ = fmt.Fprintf(
			w,
			"%-8s decks %6d in order %6d (%.2f%%) longest reverse run %d shift p99 %d max %d: %s\n",
			p.name, o.Decks, o.InOrder, 100*o.Share(), o.Reverse, o.Shift99, o.ShiftMax, verdict,
		)
	}
}
