//go:build mage

package main

import (
	"os"
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// Enhance holds the targets of the enhancement sprite pipeline (package
// enhance). The work dir is tmp/enhance; see sources/enhance/README.md.
type Enhance mg.Namespace

const geminiSecrets = "../infrastructure/secrets/gcp.sops.json"

// Run runs a new pass end to end: prepare, generate (one Gemini batch),
// cut, compose, publish (local) and review. tag names the new run dir; houses is a comma
// list of ribbon houses, or "all".
func (Enhance) Run(tag, houses string) error {
	if houses == "all" {
		houses = ""
	}
	return generate(runStages, "-run", tag, "-houses", houses)
}

// Redo runs a new pass that sends only some sheets to Gemini and takes every
// other layer from the earlier run from. houses is a comma list of the
// houses to review, or "all"; sheets is a comma list of sheet names, for
// example "ribbon-dis,lightning-damage".
func (Enhance) Redo(tag, from, houses, sheets string) error {
	if strings.TrimSpace(sheets) == "" {
		return mg.Fatal(1, "enhance:redo needs the sheets to generate again")
	}
	if houses == "all" {
		houses = ""
	}
	return generate(
		runStages,
		"-run",
		tag,
		"-reuse",
		from,
		"-houses",
		houses,
		"-sheets",
		sheets,
		"-prev",
		from,
	)
}

// runStages are the stages of a new run.
var runStages = []string{"prepare", "generate", "cut", "compose", "publish", "review"}

// generate runs every stage of a new run with the Gemini key from sops.
// ENHANCE_THINKING sets the Gemini thinking level, for example HIGH;
// ENHANCE_SIZE the image size, for example 4K; ENHANCE_TRANSPARENT=1 asks
// for a transparent background.
func generate(stages []string, flags ...string) error {
	key, err := sh.Output("sops", "-d", "--extract", `["GEMINI_API_KEY"]`, geminiSecrets)
	if err != nil {
		return err
	}
	args := append([]string{"run", "./cmd/kfdata", "enhance"}, flags...)
	if level := os.Getenv("ENHANCE_THINKING"); level != "" {
		args = append(args, "-thinking", level)
	}
	if size := os.Getenv("ENHANCE_SIZE"); size != "" {
		args = append(args, "-size", size)
	}
	if os.Getenv("ENHANCE_TRANSPARENT") != "" {
		args = append(args, "-transparent")
	}
	args = append(args, stages...)
	return sh.RunWithV(map[string]string{"GEMINI_API_KEY": key}, "go", args...)
}

// Rebuild cuts, composes, publishes (local) and reviews a run again from its saved replies,
// with no Gemini call. Use it after a change to the cuts or the code.
func (Enhance) Rebuild(tag string) error {
	return kfdata("enhance", "-run", tag, "cut", "compose", "publish", "review")
}

// Serve serves the review pages of tmp/enhance on 127.0.0.1:8765.
func (Enhance) Serve() error {
	return kfdata("enhance", "serve")
}

// Publish writes the layers of an approved run and uploads them to
// images/enhance/v3 in the public card bucket, where the deck site reads
// them.
func (Enhance) Publish(tag string) error {
	return kfdata(
		"enhance",
		"-run",
		tag,
		"-dest",
		"gs://mklv-keyforge-cards-public/images/enhance/v3",
		"publish",
	)
}

// Plates asks Gemini for the grey corner plates of a run (one batch) and
// lays them on their houseless corners. ENHANCE_THINKING and ENHANCE_SIZE
// apply.
func (Enhance) Plates(tag string) error {
	return generate([]string{"plates", "plates-cut"}, "-run", tag)
}

// PlatesCut lays the saved plate replies of a run on their corners again.
func (Enhance) PlatesCut(tag string) error {
	return kfdata("enhance", "-run", tag, "plates-cut")
}

// PlatesRecolor asks Gemini to recolor the grey plates of a run for each
// house, then lays the replies on the grey plates.
func (Enhance) PlatesRecolor(tag string) error {
	return generate([]string{"recolor", "recolor-cut"}, "-run", tag)
}

// PlatesRecolorCut lays the saved recolor replies of a run again.
func (Enhance) PlatesRecolorCut(tag string) error {
	return kfdata("enhance", "-run", tag, "recolor-cut")
}
