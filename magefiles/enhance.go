//go:build mage

package main

import (
	"strings"

	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// Enhance holds the targets of the enhancement sprite pipeline (package
// enhance). The work dir is tmp/enhance; see sources/enhance/README.md.
type Enhance mg.Namespace

const geminiSecrets = "../infrastructure/secrets/gcp.sops.json"

// Run runs a new pass end to end: prepare, generate (one Gemini batch),
// cut, compose and review. tag names the new run dir; houses is a comma
// list of ribbon houses, or "all".
func (Enhance) Run(tag, houses string) error {
	if houses == "all" {
		houses = ""
	}
	return generate("-run", tag, "-houses", houses)
}

// Redo runs a new pass that sends only some sheets to Gemini and copies the
// replies of the earlier run from for the rest. sheets is a comma list of
// sheet names, for example "ribbon-dis,lightning".
func (Enhance) Redo(tag, from, sheets string) error {
	if strings.TrimSpace(sheets) == "" {
		return mg.Fatal(1, "enhance:redo needs the sheets to generate again")
	}
	return generate("-run", tag, "-reuse", from, "-sheets", sheets)
}

// generate runs every stage of a new run with the Gemini key from sops.
func generate(flags ...string) error {
	key, err := sh.Output("sops", "-d", "--extract", `["GEMINI_API_KEY"]`, geminiSecrets)
	if err != nil {
		return err
	}
	args := append([]string{"run", "./cmd/kfdata", "enhance"}, flags...)
	args = append(args, "prepare", "generate", "cut", "compose", "review")
	return sh.RunWithV(map[string]string{"GEMINI_API_KEY": key}, "go", args...)
}

// Rebuild cuts, composes and reviews a run again from its saved replies,
// with no Gemini call. Use it after a change to the cuts or the code.
func (Enhance) Rebuild(tag string) error {
	return kfdata("enhance", "-run", tag, "cut", "compose", "review")
}

// Serve serves the review pages of tmp/enhance on 127.0.0.1:8765.
func (Enhance) Serve() error {
	return kfdata("enhance", "serve")
}
