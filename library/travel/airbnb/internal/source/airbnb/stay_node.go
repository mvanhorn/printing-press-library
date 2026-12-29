package airbnb

import (
	"slices"
	"strings"
)

// Current room pages store listing content on node. The presentation
// sections can still be present but contain only layout and type names.
func (l *Listing) readStayNode(node map[string]any) {
	pdp := asMap(node["pdpPresentation"])
	if title := clean(str(pathValue(node, "description", "name", "localizedStringWithTranslationPreference"))); title != "" {
		l.Title, l.Name = title, title
	}
	if text := clean(str(pathValue(pdp, "descriptions", "longDescriptionHtml", "localizedStringWithTranslationPreference"))); text != "" {
		l.Description = text
	}
	if host := clean(str(pathValue(pdp, "hostInfo", "passportData", "name"))); host != "" {
		l.HostName = host
	}
	if coord := coordFromMap(asMap(pathValue(node, "location", "coordinate"))); coord != nil {
		l.Coordinate = coord
	}
	if city := clean(str(pdp["localizedLocation"])); city != "" {
		l.City = city
	}
	if parts := strings.Split(str(pathValue(pdp, "location", "subtitle")), ","); len(parts) >= 3 {
		l.Region = clean(parts[1])
	}
	if capacity := int(num(node["personCapacity"])); capacity > 0 {
		l.SleepsMax = capacity
	}
	groups := asSlice(pathValue(pdp, "amenities", "seeAllAmenitiesGroups"))
	if len(groups) > 0 {
		l.Amenities = nil
		seen := make(map[string]bool)
		for _, group := range groups {
			for _, item := range asSlice(asMap(group)["amenities"]) {
				amenity := asMap(item)
				if title := clean(str(amenity["title"])); amenity["available"] == true && title != "" && !seen[title] {
					seen[title] = true
					l.Amenities = append(l.Amenities, title)
				}
			}
		}
	}
	seen := make(map[string]bool)
	l.PhotosByRoom = make(map[string][]string)
	for _, stop := range asSlice(pathValue(pdp, "mediaTour", "stops")) {
		room := clean(str(asMap(stop)["name"]))
		for _, item := range asSlice(asMap(stop)["items"]) {
			uri := str(pathValue(item, "image", "uri"))
			if uri == "" {
				continue
			}
			if !seen[uri] {
				seen[uri] = true
				l.Photos = append(l.Photos, uri)
			}
			if room != "" && !slices.Contains(l.PhotosByRoom[room], uri) {
				l.PhotosByRoom[room] = append(l.PhotosByRoom[room], uri)
			}
		}
	}
	for _, edge := range asSlice(pathValue(node, "contextualizedMedia", "edges")) {
		if uri := str(pathValue(edge, "node", "uri")); uri != "" && !seen[uri] {
			seen[uri] = true
			l.Photos = append(l.Photos, uri)
		}
	}
}
