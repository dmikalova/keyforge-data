package groups

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// The place of a group comes from its city, with the GeoNames gazetteer
// (https://www.geonames.org, CC BY 4.0). The gazetteer is a set of local
// files, so the geocode sends no request and costs nothing. The place is
// the center of the city, not the address of the group: the page uses it
// only to sort the groups by distance.

// GeoNamesCredit is the attribution that a page shows with the places.
const GeoNamesCredit = "Places: GeoNames (geonames.org), CC BY 4.0"

// Gazetteer finds the place of a city.
type Gazetteer struct {
	// countries maps a folded country name to its ISO code.
	countries map[string]string
	// regions maps "US.WA" to the folded name of the region.
	regions map[string]string
	// cities maps a folded city name to the places with the name.
	cities map[string][]place
}

type place struct {
	country, admin1 string
	lat, lng        float64
	population      int
}

// NewGazetteer reads the GeoNames files: a cities file (cities1000.txt),
// admin1CodesASCII.txt and countryInfo.txt.
func NewGazetteer(cities, admin1, countries io.Reader) (*Gazetteer, error) {
	g := &Gazetteer{
		countries: map[string]string{},
		regions:   map[string]string{},
		cities:    map[string][]place{},
	}

	err := eachRow(countries, func(f []string) {
		if len(f) > 4 {
			g.countries[placeKey(f[4])] = f[0]
		}
	})
	if err != nil {
		return nil, fmt.Errorf("countries: %w", err)
	}

	err = eachRow(admin1, func(f []string) {
		if len(f) > 2 {
			g.regions[f[0]] = placeKey(f[2])
		}
	})
	if err != nil {
		return nil, fmt.Errorf("admin1: %w", err)
	}

	err = eachRow(cities, func(f []string) {
		if len(f) < 15 {
			return
		}

		lat, err1 := strconv.ParseFloat(f[4], 64)
		lng, err2 := strconv.ParseFloat(f[5], 64)
		pop, _ := strconv.Atoi(f[14])

		if err1 != nil || err2 != nil {
			return
		}

		p := place{country: f[8], admin1: f[10], lat: lat, lng: lng, population: pop}
		seen := map[string]bool{}

		for _, n := range append([]string{f[1], f[2]}, strings.Split(f[3], ",")...) {
			if k := placeKey(n); k != "" && !seen[k] {
				seen[k] = true
				g.cities[k] = append(g.cities[k], p)
			}
		}
	})
	if err != nil {
		return nil, fmt.Errorf("cities: %w", err)
	}

	return g, nil
}

// eachRow calls fn with the tab-separated fields of each line that is not
// a comment.
func eachRow(r io.Reader, fn func([]string)) error {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 1<<20), 1<<24)

	for s.Scan() {
		line := s.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fn(strings.Split(line, "\t"))
	}

	return s.Err()
}

// parenthetical matches "(West)" in "Los Angeles (West)".
var parenthetical = regexp.MustCompile(`\s*\([^)]*\)`)

// placeKey returns the form of a place name for the lookup: folded, without
// dots and without a note in parentheses. "Washington, D.C." is
// "washington-dc".
func placeKey(s string) string {
	s = parenthetical.ReplaceAllString(s, "")

	return Slug(strings.ReplaceAll(s, ".", ""))
}

// Locate returns the place of a city. With a region, it prefers a city in
// the region. Of the cities with the name, it takes the largest.
func (g *Gazetteer) Locate(country, region, city string) (lat, lng float64, ok bool) {
	code := g.countries[placeKey(country)]
	if code == "" || city == "" {
		return 0, 0, false
	}

	var best, bestInRegion *place

	for i, p := range g.cities[placeKey(city)] {
		if p.country != code {
			continue
		}

		c := &g.cities[placeKey(city)][i]
		if best == nil || p.population > best.population {
			best = c
		}

		if region != "" && g.regions[code+"."+p.admin1] == placeKey(region) &&
			(bestInRegion == nil || p.population > bestInRegion.population) {
			bestInRegion = c
		}
	}

	if bestInRegion != nil {
		best = bestInRegion
	} else if region != "" && best != nil && g.hasRegion(code, region) {
		// The region is known, and the city is not in it: a city of the
		// same name in another region is not the group's city.
		return 0, 0, false
	}

	if best == nil {
		return 0, 0, false
	}

	return round(best.lat), round(best.lng), true
}

// hasRegion reports whether the gazetteer knows the region of a country.
func (g *Gazetteer) hasRegion(code, region string) bool {
	k := placeKey(region)

	for c, name := range g.regions {
		if name == k && strings.HasPrefix(c, code+".") {
			return true
		}
	}

	return false
}

// round keeps 3 decimals (about 100 m): the place is a city center.
func round(f float64) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 3, 64), 64)

	return v
}

// Geocode sets the place of each group that has a city and no place. It
// returns the groups that it did not find, as "name (city, country)".
func (f *File) Geocode(g *Gazetteer) (found int, missed []string) {
	for i := range f.Groups {
		gr := &f.Groups[i]
		if gr.Lat != nil || gr.City == "" {
			continue
		}

		lat, lng, ok := g.Locate(gr.Country, gr.Region, gr.City)
		if !ok {
			missed = append(missed, fmt.Sprintf("%s (%s, %s)", gr.Name, gr.City, gr.Country))

			continue
		}

		gr.Lat, gr.Lng = &lat, &lng
		found++
	}

	return found, missed
}
