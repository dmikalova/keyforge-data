//go:build mage

package main

import (
	"github.com/magefile/mage/mg"
	"github.com/magefile/mage/sh"
)

// groupsDst is the published groups file that learn.keyforge.cards reads.
const groupsDst = "gs://mklv-keyforge-cards-public/data/community/local-groups.json"

// Groups holds the targets for the local groups file
// (sources/groups/groups.json).
type Groups mg.Namespace

// Check validates the groups file.
func (Groups) Check() error { return kfdata("groups", "check") }

// Publish validates the groups file and uploads it to the public bucket. The
// cache time is five minutes, so a reviewed change shows soon.
func (Groups) Publish() error {
	mg.Deps(Groups.Check)

	return sh.RunV("gcloud", "storage", "cp",
		"--cache-control=public, max-age=300",
		"--content-type=application/json",
		groupsFile, groupsDst)
}

// groupsFile is the curated groups file.
const groupsFile = "sources/groups/groups.json"
