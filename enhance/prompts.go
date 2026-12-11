package enhance

import (
	"fmt"
	"strings"
)

// The briefs. Every request is stateless: image 1 is the sheet of
// references, image 2 (if any) has other scans of the same parts in the
// same cells. No earlier output goes back in.

const briefCommon = `Image 1 is a 3 x 2 sprite sheet on flat pure green (#00FF00). Each filled cell holds one part of the bonus-icon column of a KeyForge card, cut from a scan of a printed card and enlarged 4 times, so it is soft, grainy and has halftone dots.

Repaint every cell as clean, crisp, print-quality card art at full resolution: no halftone dots, no scan grain, no blur, no JPEG noise. Keep the exact silhouette, position, size and angle of each part. The parts are cut out again with fixed paths, so a shift, a new outline or a changed shape breaks them. Do not move, merge, add or remove cells. Treat every cell on its own: do not copy a shape, a pattern or a detail from one cell into another.

Style of the card frame: painted surfaces with a faint, even grain; broad, soft bevels; highlights are soft gradients along the bevel, never thin, sharp white lines; the dark outline is even. Keep everything outside the parts flat #00FF00 with no shadow, glow, texture or border. No text, no labels, no numbers that are not in the art.

On a card the places overlap: each place goes under the bottom of the place above it. Flat magenta (#FF00FF) inside a part marks where the place above covers it. Paint the part there as it continues under the place above: the same surface, with no rim, edge, line or shadow along the magenta border. Leave no magenta.`

const briefAlt = `

Image 2 has the same grid. Where one of its cells is filled, it is another scan of the same part. Use it only for detail; take the shape and position from image 1.`

var briefGems = briefCommon + `

The parts: cell 1 to cell 5 are the Æmber gems of places 1 to 5 of the column, top to bottom. Each gem is a faceted orange-gold crystal with a dark outline. The five gems differ in outline and facets; keep the outline and facets of each cell exactly, and do not make the gems alike. Restore crisp, smooth facets: a bright pale-yellow top facet with a soft white glint, warm orange side facets, a deep orange-red shadow facet at the bottom. Each facet is a smooth gradient with no grain. Cell 6 is empty: leave it green.`

var briefLightning = briefCommon + `

The parts: cell 1 to cell 5 are the dark navy enhancement plates of places 1 to 5 of the column, each with a bonus icon on it. Paint the plate only: take the icon away and continue the plate under it, with the deep navy surface and the white-blue electric lightning lines as they run. Each place has its own lightning pattern: keep the lightning of each cell where it is in that cell. The plate has a dark rim and a soft inner bevel along its outline. Cell 1 is a pointed plate with six sides. Cells 2 to 5 are parallelograms: their top edge is hidden under the place above, so give them no top rim and no inner line near the top. A piece of the icon of the place above can show in the top corner: paint plate there too. Do not draw the outline of cell 1 inside the other cells. Cell 6 is empty: leave it green.` + briefAlt

var briefIcons = briefCommon + `

The parts: each cell is one bonus icon on a scanned plate. Paint the icon only, on flat #00FF00: take away the plate and the lightning around it, and keep the icon at the same position, size and angle.
- Cell 1, capture: an Æmber gem crossed by a dark gray bar.
- Cell 2, damage: a red burst with many points.
- Cell 3, draw: a light-blue card with a white plus.
- Cell 4, discard: a purple card with a white minus.
- Cell 5, power: a red octagon badge with a white "+1". Make the badge rim and the "+1" crisp and clearly defined.
Cell 6 is empty: leave it green.
The icons are flat-colored with soft shading, an even dark outline, and broad, soft highlights.` + briefAlt

func briefRibbons(h House) string {
	return briefCommon + fmt.Sprintf(`

The parts: cell 1 to cell 5 are the %[1]s house ribbon at places 1 to 5 of the column, each with an Æmber gem on it. The ribbon color is %[2]s. Some cells are scans of real %[1]s cards; the others are a ribbon of another house recolored to %[1]s.

Make the five ribbons one consistent set: the same %[1]s color, the same faint painted grain, the same soft bevel width and highlight, and the same engraved groove line inside the rim. Use the best cell as the model for the others. Keep the shape of each cell: cell 1 is a pointed plate with six sides; cells 2 to 5 are parallelograms whose top edge is hidden under the place above, so give them no top rim and no inner line near the top. Paint the ribbons with real detail, not as flat shapes. Keep the gem in each cell as it is; it is replaced later.`, h.Name, hexColor(h)) + briefAlt
}

func hexColor(h House) string {
	return fmt.Sprintf("#%02X%02X%02X", h.Color.R, h.Color.G, h.Color.B)
}

// prompt is the brief of a sheet, with the line about image 2 only when it
// has one.
func (s *Sheet) prompt(hasAlt bool) string {
	b := s.Brief
	if !hasAlt {
		b = strings.TrimSuffix(b, briefAlt)
	}
	if s.Context != nil {
		b += briefContext
	}
	return b
}

var briefBadges = briefCommon + `

The parts: each filled cell is the round badge of one house, the bonus house icon of KeyForge: a colored disc with the house emblem on it. Image 1 has the official badge, small and enlarged, so it is soft. Restore it crisp at full resolution: keep the exact circle, position and size, and keep the emblem design and colors exactly. Give the disc an even dark outline, as on the printed card, and soft shading like the other card icons. The badges are separate: do not mix emblems between cells.` + briefAlt

const briefContext = `

The cell after the last part shows the whole column of a real card, small, for context only: how the places stack top to bottom, each place under the one above it. Do not repaint it and do not copy it into the other cells.`

var iconNames = map[string]string{
	Amber:     "Æmber gem",
	"capture": "capture icon (an Æmber gem crossed by a dark gray bar)",
	"damage":  "damage icon (a red burst with many points)",
	"draw":    "draw icon (a light-blue card with a white plus)",
	"discard": "discard icon (a purple card with a white minus)",
	"power":   "power icon (a red octagon badge with a white +1)",
}

func briefLightningKind(kind string) string {
	return briefCommon + fmt.Sprintf(`

The parts: cell 1 to cell 5 are the dark navy enhancement plates of places 1 to 5 of the column, each under the %[1]s. Paint the plate: the deep navy surface with the white-blue electric lightning lines of that cell. Each place has its own lightning pattern: keep it where it is in that cell. The plate has a dark rim and a soft inner bevel along its outline, and a raised, beveled edge that follows the outline of the icon on it, as in the scans: paint that edge crisp and even, close around the icon. Keep the icon in each cell as it is; it is replaced later. Cell 1 is a pointed plate with six sides. Cells 2 to 5 are parallelograms whose top part goes under the place above.`, iconNames[kind]) + briefAlt
}

func briefRecolor(h, master House) string {
	return briefCommon + fmt.Sprintf(`

The parts: cell 1 to cell 5 are the %[1]s house ribbon at places 1 to 5 of the column, each with an Æmber gem on it. They are a finished, high-quality set of %[2]s ribbons, recolored by machine to %[1]s (%[3]s). The shapes, bevels, groove lines, highlights and detail are right. Only the color and the surface are a rough guess.

Paint each cell as a real %[1]s ribbon: the exact %[1]s ribbon color, shading and surface texture of real %[1]s cards, as in image 2 and in the context cell. Keep everything else of each cell exactly: the silhouette, the bevel, the groove line, the highlights, and the gem. Make the five ribbons one consistent set.`, h.Name, master.Name, hexColor(h)) + briefAlt
}
