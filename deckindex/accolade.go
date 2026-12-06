package deckindex

import (
	"slices"
	"strings"
)

// AccoladeSource is the folder of the accolade images of Master Vault.
const AccoladeSource = "https://mastervault-storage-prod.s3.amazonaws.com/media/accolades/"

// AccoladeFolder is the folder of the accolade images in the public bucket.
// The index build copies each Master Vault accolade image there as WebP.
const AccoladeFolder = "images/accolades/"

// AccoladeImagePath returns the path in the public bucket of the copy of a
// Master Vault accolade image: AccoladeFolder, the file name without its
// extension, and ".webp". It reports false for an image that is not under
// AccoladeSource, or a file name with a character other than a letter, a
// digit, "_" or "-".
func AccoladeImagePath(mvImage string) (string, bool) {
	name, ok := strings.CutPrefix(mvImage, AccoladeSource)
	if !ok {
		return "", false
	}
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		name = name[:i]
	}
	if name == "" || strings.ContainsFunc(name, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
			r != '_' && r != '-'
	}) {
		return "", false
	}
	return AccoladeFolder + name + ".webp", true
}

// Accolades returns the accolades of the index.
func (x *Index) Accolades() []Accolade { return slices.Clone(x.s.Accolades) }
