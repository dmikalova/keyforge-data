package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/dmikalova/keyforge-data/enhance"
	"github.com/dmikalova/keyforge-data/icondraft"
)

// iconDraftCmd draws the ideas of a new icon and writes the review page:
//
//	kfdata icon-draft [-out tmp/icons] [-compare keyword/taunt,...] [name brief]
//
// With a name and a brief, Gemini draws a sheet of 4 ideas: <out>/<name>.png
// and <out>/<name>-1.svg to -4.svg. Each run writes <out>/review.html with
// every draft in out, beside the -compare icons. It reads the Gemini key
// from GEMINI_API_KEY.
func iconDraftCmd(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("icon-draft", flag.ContinueOnError)
	out := fs.String("out", "tmp/icons", "the folder of the drafts and the review page")
	ref := fs.String(
		"ref",
		"sources/icons/style-ref.png",
		"the style reference: a sheet of our icons",
	)
	icons := fs.String("icons", "assets/icons", "the shared icons")
	compare := fs.String(
		"compare",
		"",
		"current icons for the review page, such as keyword/taunt, comma list",
	)
	model := fs.String("model", "gemini-nano-banana-3", "the Gemini image model")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o750); err != nil {
		return err
	}
	switch fs.NArg() {
	case 0:
	case 2:
		if err := drawIdeas(ctx, *out, *ref, *model, fs.Arg(0), fs.Arg(1)); err != nil {
			return err
		}
	default:
		return errors.New("usage: kfdata icon-draft [flags] [name brief]")
	}
	page, err := reviewPage(*out, *icons, *compare)
	if err != nil {
		return err
	}
	path := filepath.Join(*out, "review.html")
	if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
		return err
	}
	log.Info("wrote the review page", "path", path)
	return nil
}

// drawIdeas asks Gemini for one sheet and cuts it into 4 SVG ideas.
func drawIdeas(ctx context.Context, out, refPath, model, name, brief string) error {
	key := os.Getenv("GEMINI_API_KEY")
	if key == "" {
		return errors.New("icon-draft: GEMINI_API_KEY is not set")
	}
	ref, err := os.ReadFile(refPath)
	if err != nil {
		return err
	}
	g := &enhance.Gemini{
		Key:   key,
		Model: model,
		Size:  "1K",
		HTTP:  &http.Client{Timeout: 5 * time.Minute},
	}
	sheet, err := icondraft.Sheet(ctx, g, name, brief, ref)
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, name+".png"), sheet, 0o600); err != nil {
		return err
	}
	svgs, err := icondraft.Cut(sheet)
	if err != nil {
		return err
	}
	for i, s := range svgs {
		if err := os.WriteFile(
			filepath.Join(out, fmt.Sprintf("%s-%d.svg", name, i+1)),
			[]byte(s),
			0o600,
		); err != nil {
			return err
		}
	}
	return nil
}

// reviewPage reads the drafts in out and the compare icons.
func reviewPage(out, icons, compare string) (string, error) {
	files, err := filepath.Glob(filepath.Join(out, "*-1.svg"))
	if err != nil {
		return "", err
	}
	slices.Sort(files)
	var drafts []icondraft.Draft
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), "-1.svg")
		d := icondraft.Draft{Name: name}
		for i := 1; i <= icondraft.Ideas; i++ {
			b, err := os.ReadFile(filepath.Join(out, fmt.Sprintf("%s-%d.svg", name, i)))
			if err != nil {
				return "", err
			}
			d.SVGs = append(d.SVGs, string(b))
		}
		drafts = append(drafts, d)
	}
	var refs []icondraft.Draft
	for c := range strings.SplitSeq(compare, ",") {
		if c = strings.TrimSpace(c); c == "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(icons, c+".svg"))
		if err != nil {
			return "", err
		}
		refs = append(refs, icondraft.Draft{Name: c, SVGs: []string{string(b)}})
	}
	return icondraft.Review(drafts, refs), nil
}
