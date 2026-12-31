package netx

import "strings"

// Region names of the server list.
const (
	regionEU     = "Europe"
	regionNA     = "North America"
	regionSA     = "South America"
	regionAsia   = "Asia"
	regionChina  = "China"
	regionME     = "Middle East"
	regionAfrica = "Africa"
	regionOC     = "Oceania"
)

// countries maps the part of Valve's description in brackets (or the whole
// description) to a country and region. The coordinates in the same list
// cannot be used for this: several entries have latitude and longitude
// swapped (Datapacket Frankfurt is given as 8.68 N, 50.11 E).
var countries = map[string][2]string{
	"washington": {"United States", regionNA}, "california": {"United States", regionNA}, "texas": {"United States", regionNA},
	"illinois": {"United States", regionNA}, "georgia": {"United States", regionNA}, "virginia": {"United States", regionNA},
	"new york": {"United States", regionNA}, "new jersey": {"United States", regionNA}, "florida": {"United States", regionNA},
	"oregon": {"United States", regionNA}, "arizona": {"United States", regionNA}, "colorado": {"United States", regionNA},
	"canada": {"Canada", regionNA}, "mexico": {"Mexico", regionNA},
	"peru": {"Peru", regionSA}, "chile": {"Chile", regionSA}, "argentina": {"Argentina", regionSA}, "brazil": {"Brazil", regionSA},
	"colombia": {"Colombia", regionSA},
	"england":  {"United Kingdom", regionEU}, "france": {"France", regionEU}, "spain": {"Spain", regionEU}, "netherlands": {"Netherlands", regionEU},
	"germany": {"Germany", regionEU}, "austria": {"Austria", regionEU}, "sweden": {"Sweden", regionEU}, "poland": {"Poland", regionEU},
	"finland": {"Finland", regionEU}, "italy": {"Italy", regionEU}, "denmark": {"Denmark", regionEU}, "norway": {"Norway", regionEU},
	"romania": {"Romania", regionEU}, "bulgaria": {"Bulgaria", regionEU}, "greece": {"Greece", regionEU}, "luxembourg": {"Luxembourg", regionEU},
	"turkey": {"Turkey", regionEU}, "russia": {"Russia", regionEU}, "ukraine": {"Ukraine", regionEU},
	"united arab emirates": {"United Arab Emirates", regionME}, "uae": {"United Arab Emirates", regionME},
	"saudi arabia": {"Saudi Arabia", regionME}, "bahrain": {"Bahrain", regionME}, "israel": {"Israel", regionME}, "qatar": {"Qatar", regionME},
	"south africa": {"South Africa", regionAfrica}, "egypt": {"Egypt", regionAfrica}, "kenya": {"Kenya", regionAfrica}, "nigeria": {"Nigeria", regionAfrica},
	"india": {"India", regionAsia}, "singapore": {"Singapore", regionAsia}, "hong kong": {"Hong Kong", regionAsia}, "japan": {"Japan", regionAsia},
	"south korea": {"South Korea", regionAsia}, "taiwan": {"Taiwan", regionAsia}, "philippines": {"Philippines", regionAsia},
	"thailand": {"Thailand", regionAsia}, "indonesia": {"Indonesia", regionAsia}, "vietnam": {"Vietnam", regionAsia}, "malaysia": {"Malaysia", regionAsia},
	"china":     {"China", regionChina},
	"australia": {"Australia", regionOC}, "new zealand": {"New Zealand", regionOC}, "guam": {"Guam", regionOC},
}

// placeOf returns the country and region of a relay location, or "" for a
// name this version does not know. An unknown place is not guessed.
func placeOf(desc string) (country, region string) {
	name := desc
	if i, j := strings.LastIndexByte(desc, '('), strings.LastIndexByte(desc, ')'); i >= 0 && j > i {
		name = desc[i+1 : j]
	}
	p := countries[strings.ToLower(strings.TrimSpace(name))]
	return p[0], p[1]
}

// regionBox is a rough frame around a region: min lat, max lat, min lon,
// max lon.
var regionBox = map[string][4]float64{
	regionEU: {34, 72, -25, 60}, regionNA: {7, 72, -170, -50}, regionSA: {-56, 13, -82, -34}, regionAsia: {-11, 55, 60, 150},
	regionChina: {18, 54, 73, 135}, regionME: {12, 40, 34, 64}, regionAfrica: {-35, 38, -18, 52}, regionOC: {-48, 21, 110, 180},
}

// position returns the coordinates of a location, with swapped values put
// right and impossible ones reported as unknown.
func position(p SDRPop) (lat, lon float64, ok bool) {
	if len(p.Geo) < 2 {
		return 0, 0, false
	}
	lat, lon = p.Lat(), p.Lon()
	_, region := placeOf(p.Desc)
	b, known := regionBox[region]
	in := func(lat, lon float64) bool { return lat >= b[0] && lat <= b[1] && lon >= b[2] && lon <= b[3] }
	switch {
	case !known || in(lat, lon):
		return lat, lon, true
	case in(lon, lat):
		return lon, lat, true
	}
	return 0, 0, false
}
