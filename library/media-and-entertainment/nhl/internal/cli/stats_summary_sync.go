// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written (PATCH nhl-stats-summary-sync-paging): scopes stats-summary rows
// by gameTypeId from cayenneExp so regular-season and playoff syncs never collide.

package cli

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/nhl/internal/store"
)

var (
	statsSummaryGameTypeEqRe    = regexp.MustCompile(`(?i)^gameTypeId\s*=\s*([0-9]+)$`)
	statsSummaryGameTypeIdentRe = regexp.MustCompile(`(?i)\bgameTypeId\b`)
)

// validateStatsSummarySyncParams extracts the single gameTypeId targeted by a
// stats-summary sync from the effective query parameters, rejecting ambiguous
// or unsupported combinations before any request or store write happens.
func validateStatsSummarySyncParams(userParams *syncUserParams) (int, error) {
	params := map[string]string{}
	userParams.applyTo("stats-summary", params, false)

	for k, v := range params {
		val := strings.ToLower(strings.TrimSpace(v))
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "isaggregate":
			if val != "" && val != "false" && val != "0" {
				return 0, fmt.Errorf("stats-summary sync does not support isAggregate=%s (aggregate rows omit seasonId and cannot be keyed per season)", v)
			}
		case "isgame":
			if val != "" && val != "false" && val != "0" {
				return 0, fmt.Errorf("stats-summary sync does not support isGame=%s (per-game rows would collide on playerId+seasonId+gameTypeId)", v)
			}
		}
	}

	return parseStatsSummaryGameType(params["cayenneExp"])
}

// parseStatsSummaryGameType requires cayenneExp to constrain every returned row
// to a single positive integer gameTypeId (e.g. "seasonId=20252026 and gameTypeId=2").
// Because NHL stats/rest summary rows omit gameTypeId, syncing without a single
// unambiguous game type would mix or overwrite regular-season and playoff rows.
func parseStatsSummaryGameType(cayenneExp string) (int, error) {
	expr := stripOuterParens(strings.TrimSpace(cayenneExp))
	if expr == "" {
		return 0, fmt.Errorf("stats-summary sync requires gameTypeId=<id> in cayenneExp (e.g. 'seasonId=20252026 and gameTypeId=2')")
	}
	clauses, hasTopOr, err := splitTopLevelCayenneAnd(expr)
	if err != nil {
		return 0, fmt.Errorf("invalid cayenneExp %q: %w", cayenneExp, err)
	}
	if hasTopOr {
		return 0, fmt.Errorf("stats-summary sync does not support top-level OR in cayenneExp %q; constrain the sync to a single gameTypeId=<id>", cayenneExp)
	}

	found := false
	gameType := 0
	for _, rawClause := range clauses {
		clause := stripOuterParens(strings.TrimSpace(rawClause))
		if m := statsSummaryGameTypeEqRe.FindStringSubmatch(clause); m != nil {
			n, convErr := strconv.Atoi(m[1])
			if convErr != nil || n <= 0 {
				return 0, fmt.Errorf("invalid gameTypeId %q in cayenneExp: must be a positive integer (e.g. 2 for regular season, 3 for playoffs)", m[1])
			}
			if found && n != gameType {
				return 0, fmt.Errorf("conflicting gameTypeId filters (%d and %d) in cayenneExp", gameType, n)
			}
			found = true
			gameType = n
			continue
		}
		if statsSummaryGameTypeIdentRe.MatchString(clause) {
			return 0, fmt.Errorf("unsupported gameTypeId expression %q in cayenneExp; use a single top-level gameTypeId=<id> filter (e.g. gameTypeId=2)", clause)
		}
	}
	if !found {
		return 0, fmt.Errorf("stats-summary sync requires a single gameTypeId=<id> filter in cayenneExp (e.g. 'seasonId=20252026 and gameTypeId=2') so regular-season and playoff rows do not overwrite each other")
	}
	return gameType, nil
}

// attachStatsSummaryGameType stamps gameTypeId onto each stats-summary JSON
// object when omitted by the API so stored rows carry their game type and key
// cleanly on playerId+seasonId+gameTypeId.
func attachStatsSummaryGameType(items []json.RawMessage, gameType int) ([]json.RawMessage, error) {
	want := strconv.Itoa(gameType)
	out := make([]json.RawMessage, len(items))
	for i, item := range items {
		obj, err := store.DecodeJSONObject(item)
		if err != nil {
			out[i] = item
			continue
		}
		if rawGT, exists := obj["gameTypeId"]; exists && rawGT != nil {
			got := strings.TrimSpace(store.ResourceIDString(rawGT))
			if got != "" && got != "<nil>" && got != want {
				return nil, fmt.Errorf("stats-summary row gameTypeId %q does not match queried gameTypeId %s", got, want)
			}
		}
		obj["gameTypeId"] = gameType
		encoded, err := json.Marshal(obj)
		if err != nil {
			return nil, fmt.Errorf("encoding stats-summary row with gameTypeId: %w", err)
		}
		out[i] = encoded
	}
	return out, nil
}

func stripOuterParens(s string) string {
	for {
		s = strings.TrimSpace(s)
		if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
			return s
		}
		depth := 0
		var quote byte
		wrapsAll := true
		for i := 0; i < len(s); i++ {
			ch := s[i]
			if quote != 0 {
				if ch == '\\' && i+1 < len(s) {
					i++
					continue
				}
				if ch == quote {
					quote = 0
				}
				continue
			}
			switch ch {
			case '\'', '"':
				quote = ch
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 && i < len(s)-1 {
					wrapsAll = false
				}
			}
			if !wrapsAll {
				break
			}
		}
		if !wrapsAll || depth != 0 || quote != 0 {
			return s
		}
		s = s[1 : len(s)-1]
	}
}

func isCayenneIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func matchCayenneKeyword(s string, idx int, kw string) bool {
	end := idx + len(kw)
	if end > len(s) || !strings.EqualFold(s[idx:end], kw) {
		return false
	}
	if idx > 0 && isCayenneIdentChar(s[idx-1]) {
		return false
	}
	if end < len(s) && isCayenneIdentChar(s[end]) {
		return false
	}
	return true
}

func splitTopLevelCayenneAnd(s string) ([]string, bool, error) {
	var parts []string
	depth := 0
	var quote byte
	start := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == '\\' && i+1 < len(s) {
				i++
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, false, fmt.Errorf("unbalanced parentheses")
			}
		default:
			if depth == 0 {
				if matchCayenneKeyword(s, i, "or") {
					return nil, true, nil
				}
				if matchCayenneKeyword(s, i, "and") {
					parts = append(parts, s[start:i])
					i += 2 // loop increments by 1 to step past "and"
					start = i + 1
				}
			}
		}
	}
	if quote != 0 {
		return nil, false, fmt.Errorf("unterminated string literal")
	}
	if depth != 0 {
		return nil, false, fmt.Errorf("unbalanced parentheses")
	}
	parts = append(parts, s[start:])
	return parts, false, nil
}
