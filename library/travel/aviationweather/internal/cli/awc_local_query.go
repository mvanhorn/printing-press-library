// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"regexp"
	"sort"
	"strings"
)

var awcStationIDPattern = regexp.MustCompile(`^[A-Z0-9]{3,4}$`)

// awcResponseFormatParams only choose the response encoding. They never
// select rows, so local reads ignore them.
var awcResponseFormatParams = map[string]bool{"format": true}

// awcAdjustLocalQuery translates AWC query parameters into local-store
// filters. The generic parser treats every unknown parameter as a stored
// field to match exactly, but AWC parameters are selectors: `ids=KSEA` means
// rows whose icaoId is KSEA, and `format=json` is not a row field at all.
//
//   - format is dropped (response encoding only).
//   - a single station id becomes icaoId equality.
//   - every other AWC selector (several ids, @state lists, bbox, hours, date,
//     age, distance, ...) cannot be reproduced from stored rows, so it is
//     reported as row-selecting and the local read fails closed instead of
//     returning a wrong or empty answer.
func awcAdjustLocalQuery(q *localListQuery) {
	keys := make([]string, 0, len(q.equality))
	for key := range q.equality {
		keys = append(keys, key)
	}
	translated := map[string]string{}
	for _, key := range keys {
		val := strings.TrimSpace(q.equality[key])
		lower := strings.ToLower(key)
		switch {
		case awcResponseFormatParams[lower]:
			// Not a row filter.
		case lower == "ids":
			id := strings.ToUpper(val)
			if awcStationIDPattern.MatchString(id) {
				translated["icaoId"] = id
			} else {
				q.rowSelecting = append(q.rowSelecting, key)
			}
		default:
			q.rowSelecting = append(q.rowSelecting, key)
		}
	}
	q.equality = translated
	sort.Strings(q.rowSelecting)
}
