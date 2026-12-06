// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"strings"
)

// validateLookupArg rejects identifiers adsb.lol cannot match. The API answers
// garbage IDs with 200 and an empty list (or null for airports), which would
// otherwise look like "no aircraft right now" instead of a typo.
func validateLookupArg(kind, v string) error {
	v = strings.TrimSpace(v)
	ok := false
	want := ""
	switch kind {
	case "icao_hex":
		want = "a 6-digit ICAO hex address like a03235 (a leading ~ marks a non-ICAO address)"
		ok = isHexID(strings.TrimPrefix(v, "~"))
	case "callsign":
		want = "a callsign of 1-8 letters and digits like AAL10"
		ok = len(v) >= 1 && len(v) <= 8 && isAlnum(v, false)
	case "registration":
		want = "a registration of letters, digits and dashes like N111ZM or G-KELS"
		ok = len(v) >= 2 && len(v) <= 10 && isAlnum(v, true)
	case "squawk":
		want = "a 4-digit octal squawk code like 7700"
		ok = len(v) == 4 && strings.Trim(v, "01234567") == ""
	case "aircraft_type":
		want = "an ICAO type designator of 2-4 letters and digits like A320 or C17"
		ok = len(v) >= 2 && len(v) <= 4 && isAlnum(v, false)
	case "icao":
		want = "a 3-4 character ICAO airport code like KJFK"
		ok = len(v) >= 3 && len(v) <= 4 && isAlnum(v, false)
	default:
		return nil
	}
	if !ok {
		return fmt.Errorf("invalid %s %q: expected %s", strings.ReplaceAll(kind, "_", " "), cleanRemote(v), want)
	}
	return nil
}

func isAlnum(s string, allowDash bool) bool {
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case allowDash && r == '-':
		default:
			return false
		}
	}
	return s != ""
}
