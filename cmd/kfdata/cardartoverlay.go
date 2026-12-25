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

	"github.com/dmikalova/keyforge-data/cardartoverlay"
)

// cardartOverlayCmd runs stages of the enhancement sprite pipeline on one run:
//
//	kfdata cardart-overlay -run tag [-houses a,b] stage...
//	kfdata cardart-overlay -logos publish
//
// The stages are prepare, generate, resume, cut, compose, review, publish,
// accept, accept-plates and serve. A publish with no -run publishes the
// accepted Gemini outputs in sources/cardart-overlay/gemini. accept writes the
// layers of a run there, and accept-plates the plates of a plate run: run
// them only after the user approves the run.
// generate reads the Gemini key from GEMINI_API_KEY.
func cardartOverlayCmd(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("cardart-overlay", flag.ContinueOnError)
	src := fs.String("src", "sources/cardart-overlay", "the committed tables and cuts")
	work := fs.String(
		"work",
		"tmp/cardart-overlay",
		"the work dir: refs/, mv/, runs/<tag>/, review.html",
	)
	badges := fs.String("badges", "assets/icons/house-circle", "the house badges, <slug>.png")
	run := fs.String("run", "", "the run tag: runs/<tag>")
	js := fs.String(
		"js",
		"../keyforge-decks/internal/web/static/js/cardart-overlay.js",
		"the cardart-overlay.js of the deck site, for the review page",
	)
	prev := fs.String("prev", "", "an earlier run tag to flip to on the review page")
	reuse := fs.String(
		"reuse",
		"",
		"an earlier run tag: make only -sheets and take the other layers from it",
	)
	sheets := fs.String("sheets", "", "with -reuse, the sheets to generate again, comma list")
	houses := fs.String("houses", "", "ribbon houses, comma list (default all)")
	model := fs.String("model", "gemini-nano-banana-3", "the Gemini image model")
	size := fs.String("size", "2K", "the image size: 1K, 2K or 4K")
	thinking := fs.String("thinking", "", "the thinking level, or empty for the default")
	direct := fs.Bool("direct", false, "one call a sheet instead of one batch")
	transparent := fs.Bool("transparent", false, "ask for a transparent background")
	logos := fs.Bool("logos", false, "with publish, also publish the house logo layers")
	plates := fs.String(
		"plates",
		"",
		"with publish and -logos, the run whose plates to recolor (default the accepted plates)",
	)
	accepted := fs.String("accepted", cardartoverlay.AcceptedDir, "the accepted Gemini outputs")
	dest := fs.String("dest", "", "with publish, the gs:// prefix to upload the layers to")
	addr := fs.String("addr", "127.0.0.1:8765", "the serve address")
	if err := fs.Parse(args); err != nil {
		return err
	}
	stages := fs.Args()
	if len(stages) == 0 {
		return errors.New(
			"usage: kfdata cardart-overlay -run tag stage... (prepare generate resume cut compose review publish accept accept-plates serve plates plates-resume plates-cut recolor recolor-resume recolor-cut)",
		)
	}
	if len(stages) == 1 && stages[0] == "serve" {
		log.Info("serving", "url", "http://"+*addr+"/review.html")
		srv := &http.Server{
			Addr:              *addr,
			Handler:           http.FileServer(http.Dir(*work)),
			ReadHeaderTimeout: 10 * time.Second,
		}
		return srv.ListenAndServe()
	}
	// A publish with no run publishes the accepted Gemini outputs.
	fromAccepted := *run == "" && slices.Equal(stages, []string{"publish"})
	if *run == "" && !fromAccepted {
		return errors.New("cardart-overlay: -run is required")
	}
	s, err := cardartoverlay.LoadSource(
		*src,
		filepath.Join(*work, "refs"),
		filepath.Join(*work, "mv"),
		*badges,
	)
	if err != nil {
		return err
	}
	r := &cardartoverlay.Run{Dir: filepath.Join(*work, "runs", *run), Src: s, Log: log}
	pubDir := filepath.Join(*work, "publish", *run)
	if fromAccepted {
		r.Dir = *accepted
		pubDir = filepath.Join(*work, "publish", "accepted")
	}
	if *houses != "" {
		r.Houses = strings.Split(*houses, ",")
	}
	if *reuse != "" {
		r.Reuse = filepath.Join(*work, "runs", *reuse)
	}
	if *sheets != "" {
		r.Only = strings.Split(*sheets, ",")
	}
	r.Transparent = *transparent
	r.Logos = *logos
	switch {
	case *plates != "":
		r.Plates = filepath.Join(*work, "runs", *plates, "plates")
	case fromAccepted:
		r.Plates = filepath.Join(*accepted, "plates")
	}
	pr := &cardartoverlay.PlateRun{
		Dir:  filepath.Join(*work, "runs", *run, "plates"),
		Work: *work,
		Src:  s,
		Log:  log,
	}
	gemini := func() (*cardartoverlay.Gemini, error) {
		key := os.Getenv("GEMINI_API_KEY")
		if key == "" {
			return nil, errors.New("cardart-overlay: GEMINI_API_KEY is not set")
		}
		return &cardartoverlay.Gemini{
			Key:        key,
			Model:      *model,
			Size:       *size,
			Thinking:   *thinking,
			Background: geminiBackground(*transparent),
			HTTP:       &http.Client{Timeout: 10 * time.Minute},
		}, nil
	}
	for _, st := range stages {
		log.Info("stage", "run", *run, "stage", st)
		switch st {
		case "prepare":
			err = r.Prepare()
		case "generate", "resume":
			var g *cardartoverlay.Gemini
			if g, err = gemini(); err != nil {
				return err
			}
			if st == "resume" {
				err = r.Resume(ctx, g)
			} else {
				err = r.Generate(ctx, g, !*direct)
			}
		case "plates", "plates-resume", "plates-cut", "recolor", "recolor-resume", "recolor-cut":
			err = plateStage(ctx, st, pr, gemini)
		case "cut":
			err = r.Cut()
		case "compose":
			err = r.Compose()
		case "publish":
			err = publishEnhance(ctx, log, r, pubDir, *dest)
		case "accept":
			err = r.Accept(*accepted)
		case "accept-plates":
			err = cardartoverlay.AcceptPlates(pr.Dir, filepath.Join(*accepted, "plates"))
		case "review":
			p := ""
			if *prev != "" {
				p = filepath.Join(*work, "runs", *prev)
			}
			err = r.Review(filepath.Join(*work, "review.html"), p, *js)
		default:
			return fmt.Errorf("cardart-overlay: unknown stage %q", st)
		}
		if err != nil {
			return fmt.Errorf("cardart-overlay %s: %w", st, err)
		}
	}
	return nil
}

// geminiBackground is the Gemini background setting for the -transparent flag.
func geminiBackground(transparent bool) string {
	if transparent {
		return "TRANSPARENT"
	}
	return ""
}

// publishEnhance writes the published layers of a run to dir, and uploads them to
// dest if it is set.
func publishEnhance(
	ctx context.Context,
	log *slog.Logger,
	r *cardartoverlay.Run,
	dir, dest string,
) error {
	l, err := r.Publish(dir)
	if err != nil {
		return err
	}
	log.Info("published", "dir", dir, "build", l.Build, "layers", len(l.Layers))
	if dest == "" {
		return nil
	}
	// plates.json is a report for the review. No page reads it.
	if err := uploadDir(
		ctx,
		dest,
		dir,
		func(rel string) bool { return rel != "plates.json" },
	); err != nil {
		return err
	}
	log.Info("uploaded", "dest", dest)
	return deleteStaleLayers(ctx, log, dest, dir)
}

// deleteStaleLayers deletes the layers under dest that the new build does
// not have. It runs after the upload of the new layout, so the current
// layout names none of them. A layer is immutable, so a removed layer would
// otherwise stay for good.
func deleteStaleLayers(ctx context.Context, log *slog.Logger, dest, dir string) error {
	entries, err := os.ReadDir(filepath.Join(dir, "layers"))
	if err != nil {
		return err
	}
	keep := map[string]bool{}
	for _, e := range entries {
		keep["layers/"+e.Name()] = true
	}
	up, err := newScanUploader(ctx, dest)
	if err != nil {
		return err
	}
	n, err := up.deleteExcept(ctx, "layers/", keep)
	log.Info("deleted stale layers", "layers", n)
	return err
}

// plateStage runs one stage of the plate run: a new Gemini batch, a wait for
// the saved batch, or the cut.
func plateStage(
	ctx context.Context,
	st string,
	pr *cardartoverlay.PlateRun,
	gemini func() (*cardartoverlay.Gemini, error),
) error {
	switch st {
	case "plates-cut":
		return pr.Cut()
	case "recolor-cut":
		return pr.RecolorCut()
	}
	g, err := gemini()
	if err != nil {
		return err
	}
	g.Background = geminiBackground(true)
	if err := pr.Prepare(); err != nil {
		return err
	}
	switch st {
	case "plates":
		return pr.Generate(ctx, g)
	case "recolor":
		return pr.Recolor(ctx, g)
	case "recolor-resume":
		return pr.RecolorResume(ctx, g)
	}
	return pr.Resume(ctx, g)
}
