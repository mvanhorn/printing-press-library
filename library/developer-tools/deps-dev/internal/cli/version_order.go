// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"regexp"
	"strconv"
	"strings"
)

// compareVersionsFor orders two version strings with the rules of the given
// package system: PEP 440 for PyPI, Maven ComparableVersion qualifiers for
// Maven, and SemVer for npm, Cargo, Go, NuGet and anything else.
func compareVersionsFor(system, a, b string) int {
	switch strings.ToLower(system) {
	case "pypi":
		return comparePEP440(a, b)
	case "maven":
		return compareMaven(a, b)
	default:
		return compareSemver(a, b)
	}
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// compareNumericLists compares dotted release numbers, padding with zeros.
func compareNumericLists(a, b []int) int {
	for i := 0; i < len(a) || i < len(b); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if c := cmpInt(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func atoiOr(s string, def int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return n
}

// --- SemVer (npm, Cargo, Go, NuGet) ---

func splitSemver(v string) (core []int, pre []string) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexByte(v, '+'); i >= 0 {
		v = v[:i] // build metadata (including Go's +incompatible) never orders
	}
	corePart, prePart, hasPre := strings.Cut(v, "-")
	for _, p := range strings.Split(corePart, ".") {
		core = append(core, atoiOr(p, 0))
	}
	if hasPre {
		pre = strings.Split(prePart, ".")
	}
	return core, pre
}

func compareSemver(a, b string) int {
	ca, pa := splitSemver(a)
	cb, pb := splitSemver(b)
	if c := compareNumericLists(ca, cb); c != 0 {
		return c
	}
	switch {
	case len(pa) == 0 && len(pb) == 0:
		return 0
	case len(pa) == 0:
		return 1 // a release outranks its pre-releases
	case len(pb) == 0:
		return -1
	}
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, xerr := strconv.Atoi(pa[i])
		y, yerr := strconv.Atoi(pb[i])
		switch {
		case xerr == nil && yerr == nil:
			if c := cmpInt(x, y); c != 0 {
				return c
			}
		case xerr == nil:
			return -1 // numeric identifiers sort before alphanumeric ones
		case yerr == nil:
			return 1
		default:
			if c := strings.Compare(pa[i], pb[i]); c != 0 {
				return c
			}
		}
	}
	return cmpInt(len(pa), len(pb))
}

// --- PEP 440 (PyPI) ---

var pep440Re = regexp.MustCompile(`^v?(?:(\d+)!)?(\d+(?:\.\d+)*)` +
	`(?:[-_.]?(a|alpha|b|beta|c|rc|pre|preview)[-_.]?(\d*))?` +
	`(?:-(\d+)|[-_.]?(post|rev|r)[-_.]?(\d*))?` +
	`(?:[-_.]?(dev)[-_.]?(\d*))?(?:\+([a-z0-9]+(?:[-_.][a-z0-9]+)*))?$`)

const (
	pepMinus = -1 << 30
	pepPlus  = 1 << 30
)

type pep440Key struct {
	epoch                     int
	release                   []int
	preRank, preN, post, devN int
	local                     []string
}

func parsePEP440(v string) (pep440Key, bool) {
	m := pep440Re.FindStringSubmatch(strings.ToLower(strings.TrimSpace(v)))
	if m == nil {
		return pep440Key{}, false
	}
	// Groups: 1 epoch, 2 release, 3 pre label, 4 pre n, 5 implicit post n,
	// 6 post label, 7 post n, 8 dev label, 9 dev n, 10 local label.
	k := pep440Key{epoch: atoiOr(m[1], 0), preRank: pepPlus, post: pepMinus, devN: pepPlus}
	for _, p := range strings.Split(m[2], ".") {
		k.release = append(k.release, atoiOr(p, 0))
	}
	if m[3] != "" {
		switch m[3] {
		case "a", "alpha":
			k.preRank = 0
		case "b", "beta":
			k.preRank = 1
		default:
			k.preRank = 2
		}
		k.preN = atoiOr(m[4], 0)
	}
	switch {
	case m[5] != "":
		k.post = atoiOr(m[5], 0)
	case m[6] != "":
		k.post = atoiOr(m[7], 0)
	}
	if m[8] != "" {
		k.devN = atoiOr(m[9], 0)
		// "1.0.dev1" (dev of a final release) sorts before "1.0a1".
		if m[3] == "" && k.post == pepMinus {
			k.preRank = pepMinus
		}
	}
	if m[10] != "" {
		k.local = strings.FieldsFunc(m[10], func(r rune) bool { return r == '.' || r == '-' || r == '_' })
	}
	return k, true
}

// compareLocal orders PEP 440 local labels: no label sorts first; segments
// compare numerically when both are numbers, a number beats a word, words
// compare lexically, and a longer label wins a shared prefix.
func compareLocal(a, b []string) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		x, xerr := strconv.Atoi(a[i])
		y, yerr := strconv.Atoi(b[i])
		switch {
		case xerr == nil && yerr == nil:
			if c := cmpInt(x, y); c != 0 {
				return c
			}
		case xerr == nil:
			return 1
		case yerr == nil:
			return -1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	return cmpInt(len(a), len(b))
}

// comparePEP440 orders by epoch, release (zero padded), pre, post, dev and
// finally the local label.
func comparePEP440(a, b string) int {
	ka, okA := parsePEP440(a)
	kb, okB := parsePEP440(b)
	if !okA || !okB {
		return compareSemver(a, b)
	}
	if c := cmpInt(ka.epoch, kb.epoch); c != 0 {
		return c
	}
	if c := compareNumericLists(ka.release, kb.release); c != 0 {
		return c
	}
	for _, c := range []int{cmpInt(ka.preRank, kb.preRank), cmpInt(ka.preN, kb.preN), cmpInt(ka.post, kb.post), cmpInt(ka.devN, kb.devN)} {
		if c != 0 {
			return c
		}
	}
	return compareLocal(ka.local, kb.local)
}

// --- Maven ComparableVersion (simplified) ---

var mavenTokenRe = regexp.MustCompile(`\d+|[a-zA-Z]+`)

// mavenQualifierRank orders well-known qualifiers; a release (no qualifier,
// "ga", "final", "release") is 5, and "sp" service packs sort after it.
func mavenQualifierRank(q string) int {
	switch strings.ToLower(q) {
	case "alpha", "a":
		return 1
	case "beta", "b":
		return 2
	case "milestone", "m":
		return 3
	case "rc", "cr":
		return 4
	case "snapshot":
		return 4 // just below the release it precedes
	case "", "ga", "final", "release":
		return 5
	case "sp":
		return 6
	}
	return 7 // unknown qualifiers sort after known ones, then lexically
}

func splitMaven(v string) (release []int, rest []string) {
	toks := mavenTokenRe.FindAllString(strings.TrimSpace(v), -1)
	i := 0
	for ; i < len(toks); i++ {
		n, err := strconv.Atoi(toks[i])
		if err != nil {
			break
		}
		release = append(release, n)
	}
	return release, toks[i:]
}

func compareMaven(a, b string) int {
	ra, qa := splitMaven(a)
	rb, qb := splitMaven(b)
	if c := compareNumericLists(ra, rb); c != 0 {
		return c
	}
	for i := 0; i < len(qa) || i < len(qb); i++ {
		x, y := "", ""
		if i < len(qa) {
			x = qa[i]
		}
		if i < len(qb) {
			y = qb[i]
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case xerr == nil && yerr == nil:
			if c := cmpInt(xn, yn); c != 0 {
				return c
			}
		case xerr == nil && y == "":
			if c := cmpInt(xn, 0); c != 0 {
				return c
			}
		case yerr == nil && x == "":
			if c := cmpInt(0, yn); c != 0 {
				return c
			}
		case xerr == nil:
			return 1 // a number outranks a qualifier at the same position
		case yerr == nil:
			return -1
		default:
			rx, ry := mavenQualifierRank(x), mavenQualifierRank(y)
			if c := cmpInt(rx, ry); c != 0 {
				return c
			}
			if rx == 7 {
				if c := strings.Compare(strings.ToLower(x), strings.ToLower(y)); c != 0 {
					return c
				}
			}
		}
	}
	return 0
}
