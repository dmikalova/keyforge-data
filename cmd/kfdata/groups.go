package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg" // Community card images can be JPEG.
	_ "image/png"
	"io"
	"os"
	"time"

	"github.com/dmikalova/keyforge-data/groups"
)

// groupsFile is the curated groups file, relative to the repository root.
const groupsFile = "sources/groups/groups.json"

const groupsUsage = `usage: kfdata groups <command> [flags]

commands:
  check [-file f]                       validate the groups file
  import -in page [-file f] [-source name] [-source-url url] [-checked day]
                                        merge the groups of a saved wiki page (HTML or wikitext)
  merge -in other.json [-file f]      merge the groups of another groups file (reviewed submissions)
  qr <image...>                         print the QR code text of each image (Community cards)
`

// groupsCmd runs the groups subcommands. It works on files only: the import
// reads a page that a person saved in the browser, and it fetches nothing.
func groupsCmd(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		_, _ = io.WriteString(stdout, groupsUsage)

		return errors.New("groups: no command")
	}

	switch args[0] {
	case "check":
		return groupsCheck(args[1:], stdout)
	case "import":
		return groupsImport(args[1:], stdout)
	case "merge":
		return groupsMerge(args[1:], stdout)
	case "qr":
		return groupsQR(args[1:], stdout)
	default:
		_, _ = io.WriteString(stdout, groupsUsage)

		return fmt.Errorf("groups: unknown command %q", args[0])
	}
}

func groupsCheck(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("groups check", flag.ContinueOnError)
	file := fs.String("file", groupsFile, "groups file")

	if err := fs.Parse(args); err != nil {
		return err
	}

	f, err := groups.Load(*file)
	if err != nil {
		return err
	}

	if err := f.Validate(); err != nil {
		return err
	}

	_, err = fmt.Fprintf(stdout, "%s: %d groups, updated %s\n", *file, len(f.Groups), f.Updated)

	return err
}

func groupsImport(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("groups import", flag.ContinueOnError)
	in := fs.String("in", "", "the saved page: HTML or wikitext")
	file := fs.String("file", groupsFile, "groups file to merge into")
	name := fs.String("source", "Archon Arcana", "source name of the records")
	srcURL := fs.String(
		"source-url",
		"https://archonarcana.com/Local_Groups_and_Shops",
		"source page URL",
	)
	checked := fs.String(
		"checked",
		time.Now().UTC().Format(groups.DateLayout),
		"the day the page was saved",
	)

	if err := fs.Parse(args); err != nil {
		return err
	}

	if *in == "" {
		return errors.New("groups import needs -in")
	}

	page, err := os.ReadFile(*in)
	if err != nil {
		return err
	}

	got, skipped, err := groups.Import{
		Source:  groups.Source{Name: *name, URL: *srcURL},
		Checked: *checked,
	}.Parse(page)
	if err != nil {
		return err
	}

	f, err := groups.Load(*file)
	if err != nil {
		return err
	}

	added, changed := f.Merge(got)
	if added+changed > 0 {
		f.Updated = *checked
	}

	if err := f.Validate(); err != nil {
		return err
	}

	if err := f.Save(*file); err != nil {
		return err
	}

	for _, s := range skipped {
		_, _ = fmt.Fprintln(stdout, "skipped:", s)
	}

	_, err = fmt.Fprintf(
		stdout,
		"%s: read %d groups, %d new, %d changed, %d skipped. Check the diff.\n",
		*file,
		len(got),
		added,
		changed,
		len(skipped),
	)

	return err
}

func groupsQR(paths []string, stdout io.Writer) error {
	if len(paths) == 0 {
		return errors.New("groups qr needs image files")
	}

	var errs []error

	for _, p := range paths {
		text, err := readQRFile(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			text = "-"
		}

		_, _ = fmt.Fprintf(stdout, "%s\t%s\n", p, text)
	}

	return errors.Join(errs...)
}

func readQRFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}

	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return "", err
	}

	return groups.ReadQR(img)
}

// groupsMerge merges the groups of another groups file, for example the
// reviewed group submissions or the groups of the Community card QR codes.
func groupsMerge(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("groups merge", flag.ContinueOnError)
	in := fs.String("in", "", "the groups file to merge from")
	file := fs.String("file", groupsFile, "groups file to merge into")

	if err := fs.Parse(args); err != nil {
		return err
	}

	other, err := groups.Load(*in)
	if err != nil {
		return err
	}

	if err := other.Validate(); err != nil {
		return fmt.Errorf("%s: %w", *in, err)
	}

	f, err := groups.Load(*file)
	if err != nil {
		return err
	}

	added, changed := f.Merge(other.Groups)
	if added+changed > 0 && other.Updated > f.Updated {
		f.Updated = other.Updated
	}

	if err := f.Validate(); err != nil {
		return err
	}

	if err := f.Save(*file); err != nil {
		return err
	}

	_, err = fmt.Fprintf(stdout, "%s: %d new, %d changed. Check the diff.\n", *file, added, changed)

	return err
}
