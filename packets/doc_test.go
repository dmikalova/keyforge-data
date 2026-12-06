package packets

import (
	"strings"
	"testing"
)

// TestWriteDoc checks the packet table, the section of a packet with its
// rows in role order, and a packet without rows.
func TestWriteDoc(t *testing.T) {
	r := &Rules{
		Packets: []*RulePacket{
			{
				Name: "Gizelhart's Legacy", Description: "All | of them.", PoolMin: 1,
				Rows: []RuleRow{
					{Card: "Pool Card", Role: RolePool},
					{Card: "Gizelhart", Role: RoleAnchor, Note: "a note"},
					{Card: "Core Card", Role: RoleCore, Legacy: LegacyNo},
				},
			},
			{Name: "Leader", Titular: true},
		},
		Sources: map[string]CardSource{
			"Gizelhart": {Source: SourcePacket},
			"Pool Card": {Source: SourcePool},
		},
	}
	var b strings.Builder
	if err := r.WriteDoc(&b, map[string]int{"Gizelhart's Legacy": 12}); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{
		"| [Gizelhart's Legacy](#gizelharts-legacy) | 12 | | | | 1 | All \\| of them. |\n",
		"| [Leader](#leader) | | yes | | | 0 | |\n",
		"\n## Gizelhart's Legacy\n\n> All | of them.\n\n- **Decks:** 12\n",
		"| Gizelhart | anchor | yes | | a note |\n" +
			"| Core Card | core | | no | |\n" +
			"| Pool Card | pool | no | | |\n",
		"\n## Leader\n\n- **Titular:** yes\n- **Pool minimum:** 0\n" +
			"\nNo card rows yet.\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// TestDocSlug checks the GitHub heading anchors of packet names.
func TestDocSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Dark Æmber Vault":   "dark-æmber-vault",
		"Gizelhart's Legacy": "gizelharts-legacy",
		"Auto-Frog":          "auto-frog",
		"Dino Piñata":        "dino-piñata",
	} {
		if got := docSlug(in); got != want {
			t.Errorf("docSlug(%q) = %q, want %q", in, got, want)
		}
	}
}
