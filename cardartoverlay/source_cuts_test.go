package cardartoverlay

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPolys(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"banner-mars.txt":   "# clip\n0 0\n10 0\n0 10\n",
		"art-upgrade.txt":   "41 60\n100 60\n100 100\n",
		"plate-upgrade.txt": "0 0\n5 0\n5 5\n",
		"plate1.txt":        "1 1\n2 2\n3 1\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	banners, err := readPolys(dir, "banner-")
	if err != nil {
		t.Fatal(err)
	}
	if len(banners) != 1 || len(banners["mars"]) != 3 {
		t.Errorf("banners %v", banners)
	}
	cuts, err := readPolys(dir, "art-", "plate-")
	if err != nil {
		t.Fatal(err)
	}
	if len(cuts) != 2 || len(cuts["art-upgrade"]) != 3 || len(cuts["plate-upgrade"]) != 3 {
		t.Errorf("cuts %v", cuts)
	}
}
