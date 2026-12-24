package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/dmikalova/keyforge-data/overrides"
)

// overridesCmd runs "kfdata overrides lint": it checks the override files
// against a dataset and the Community card images against the art
// directory, and fails on an error. A warning names a card of a set
// that the crawl does not have yet.
func overridesCmd(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "lint" {
		return errors.New(
			"usage: kfdata overrides lint [-dataset tmp/cards.json] [-overrides overrides] [-art assets/art]",
		)
	}
	fs := flag.NewFlagSet("overrides lint", flag.ContinueOnError)
	dataset := fs.String("dataset", "tmp/cards.json", "distilled dataset")
	dir := fs.String("overrides", "overrides", "overrides directory")
	art := fs.String("art", "assets/art", "art directory with the Community card images")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	files, err := overrides.LoadAll(*dir)
	if err != nil {
		return err
	}
	cards, err := readDataset(*dataset)
	if err != nil {
		return err
	}
	errs, warnings := 0, 0
	findings := append(overrides.Lint(files, cards), overrides.LintImages(files, os.DirFS(*art))...)
	for _, f := range findings {
		_, _ = fmt.Fprintln(stdout, f)
		if f.Error {
			errs++
		} else {
			warnings++
		}
	}
	_, _ = fmt.Fprintf(stdout, "%d errors, %d warnings\n", errs, warnings)
	if errs > 0 {
		return fmt.Errorf("the override files have %d errors", errs)
	}
	return nil
}
