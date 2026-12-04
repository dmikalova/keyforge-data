package groups

import (
	"math"
	"strings"
	"testing"
)

const (
	testCountries = "# ISO\tISO3\tnum\tfips\tCountry\n" +
		"US\tUSA\t840\tUS\tUnited States\n" +
		"GB\tGBR\t826\tUK\tUnited Kingdom\n"
	testAdmin1 = "US.WA\tWashington\tWashington\t1\n" +
		"US.OR\tOregon\tOregon\t2\n" +
		"US.DC\tWashington, D.C.\tWashington, D.C.\t3\n"
	// The columns of cities1000.txt: id, name, ascii name, other names,
	// lat, lng, class, code, country, cc2, admin1, admin2, admin3, admin4,
	// population.
	testCities = "1\tPortland\tPortland\t\t45.52345\t-122.67621\tP\tPPL\tUS\t\tOR\t\t\t\t650000\n" +
		"2\tPortland\tPortland\t\t43.66147\t-70.25533\tP\tPPL\tUS\t\tME\t\t\t\t66000\n" +
		"3\tSeattle\tSeattle\tSeattle WA\t47.60621\t-122.33207\tP\tPPL\tUS\t\tWA\t\t\t\t750000\n" +
		"4\tWatford\tWatford\t\t51.65531\t-0.39602\tP\tPPL\tGB\t\tENG\t\t\t\t130000\n" +
		"5\tWashington\tWashington\tDC,Washington DC\t38.89511\t-77.03637\tP\tPPLC\tUS\t\tDC\t\t\t\t690000\n"
)

func testGazetteer(t *testing.T) *Gazetteer {
	t.Helper()

	g, err := NewGazetteer(
		strings.NewReader(testCities),
		strings.NewReader(testAdmin1),
		strings.NewReader(testCountries),
	)
	if err != nil {
		t.Fatal(err)
	}

	return g
}

func TestLocate(t *testing.T) {
	g := testGazetteer(t)

	for _, c := range []struct {
		country, region, city string
		lat                   float64
		ok                    bool
	}{
		{"United States", "Oregon", "Portland", 45.523, true},
		{"United States", "", "Portland", 45.523, true}, // the largest
		{"United States", "Washington", "Seattle", 47.606, true},
		{"United States", "Washington, DC", "DC", 38.895, true},
		{"United Kingdom", "", "Watford", 51.655, true},
		{"United States", "Washington", "Portland", 0, false}, // not in the region
		{"Canada", "", "Seattle", 0, false},
		{"United States", "", "Nowhere", 0, false},
	} {
		lat, _, ok := g.Locate(c.country, c.region, c.city)
		if ok != c.ok || math.Abs(lat-c.lat) > 1e-9 {
			t.Errorf("Locate(%q, %q, %q) = %v, %v, want %v, %v",
				c.country, c.region, c.city, lat, ok, c.lat, c.ok)
		}
	}
}

func TestGeocode(t *testing.T) {
	f := &File{Groups: []Group{
		{Name: "A", Country: "United States", Region: "Oregon", City: "Portland"},
		{Name: "B", Country: "United States", Region: "Washington"},
		{Name: "C", Country: "United States", City: "Nowhere"},
		{Name: "D", Country: "United States", City: "Seattle", Lat: new(1.0), Lng: new(2.0)},
	}}

	found, missed := f.Geocode(testGazetteer(t))
	if found != 1 || len(missed) != 1 || f.Groups[0].Lat == nil ||
		math.Abs(*f.Groups[3].Lat-1) > 1e-9 {
		t.Errorf("found %d, missed %v, groups %+v", found, missed, f.Groups)
	}
}
