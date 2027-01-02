// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

// Dependency inputs for the lockfile audit commands. Every parser here reads
// the file as data only: nothing is executed, no package manager is invoked,
// and file size and entry counts are capped so a hostile lockfile cannot
// exhaust memory.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const (
	maxLockfileBytes = 64 << 20 // 64 MiB
	maxLockfileDeps  = 50000
)

// dep is one resolved package version from a lockfile or purl input.
type dep struct {
	Ecosystem string `json:"ecosystem"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Source    string `json:"source"`
}

// skippedDep records a lockfile dependency that cannot be mapped cleanly to a
// public OSV ecosystem (for example, local workspace packages, Git
// dependencies, alternative Cargo registries, or non-registry npm specs).
type skippedDep struct {
	Source    string `json:"source"`
	Name      string `json:"name"`
	Version   string `json:"version,omitempty"`
	DepSource string `json:"dep_source,omitempty"`
	Reason    string `json:"reason"`
}

func (d dep) key() string { return d.Ecosystem + "\x00" + d.Name + "\x00" + d.Version }

func (s skippedDep) key() string {
	return s.Source + "\x00" + s.Name + "\x00" + s.Version + "\x00" + s.DepSource + "\x00" + s.Reason
}

// loadDepInputs resolves positional inputs into deduplicated dependencies and
// any skipped entries whose sources cannot be queried against a public OSV
// ecosystem. An input starting with "pkg:" is a comma-separated list of
// package URLs; anything else is a lockfile path.
func loadDepInputs(inputs []string) ([]dep, []skippedDep, error) {
	var out []dep
	var skipped []skippedDep
	seen := map[string]bool{}
	seenSkipped := map[string]bool{}
	for _, in := range inputs {
		var deps []dep
		var sk []skippedDep
		var err error
		if strings.HasPrefix(in, "pkg:") {
			deps, err = parsePurlList(in)
		} else {
			deps, sk, err = parseLockfile(in)
		}
		if err != nil {
			return nil, nil, err
		}
		for _, d := range deps {
			if d.Name == "" || d.Version == "" {
				continue
			}
			k := d.Source + "\x00" + d.key()
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, d)
			if len(out) > maxLockfileDeps {
				return nil, nil, fmt.Errorf("too many dependencies (more than %d) across inputs", maxLockfileDeps)
			}
		}
		for _, s := range sk {
			if s.Name == "" {
				continue
			}
			k := s.key()
			if seenSkipped[k] {
				continue
			}
			seenSkipped[k] = true
			skipped = append(skipped, s)
			if len(skipped) > maxLockfileDeps {
				return nil, nil, fmt.Errorf("too many skipped dependencies (more than %d) across inputs", maxLockfileDeps)
			}
		}
	}
	sortSkipped(skipped)
	return out, skipped, nil
}

var purlTypeToEcosystem = map[string]string{
	"npm":      "npm",
	"pypi":     "PyPI",
	"golang":   "Go",
	"cargo":    "crates.io",
	"maven":    "Maven",
	"gem":      "RubyGems",
	"nuget":    "NuGet",
	"composer": "Packagist",
	"pub":      "Pub",
	"hex":      "Hex",
}

// parsePurlList parses "pkg:npm/lodash@4.17.15,pkg:pypi/django@3.2.0".
func parsePurlList(s string) ([]dep, error) {
	var out []dep
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		d, err := parsePurl(p)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func parsePurl(p string) (dep, error) {
	if !strings.HasPrefix(p, "pkg:") {
		return dep{}, fmt.Errorf("package URL %q must start with pkg:", p)
	}
	rest := strings.TrimPrefix(p, "pkg:")
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	slash := strings.Index(rest, "/")
	if slash <= 0 {
		return dep{}, fmt.Errorf("package URL %q is missing a type, e.g. pkg:npm/lodash@4.17.15", p)
	}
	typ := strings.ToLower(rest[:slash])
	nameVer := rest[slash+1:]
	at := strings.LastIndex(nameVer, "@")
	if at <= 0 || at == len(nameVer)-1 {
		return dep{}, fmt.Errorf("package URL %q needs a version, e.g. pkg:npm/lodash@4.17.15", p)
	}
	name, err := url.PathUnescape(nameVer[:at])
	if err != nil {
		return dep{}, fmt.Errorf("package URL %q: %w", p, err)
	}
	version, err := url.PathUnescape(nameVer[at+1:])
	if err != nil {
		return dep{}, fmt.Errorf("package URL %q: %w", p, err)
	}
	eco, ok := purlTypeToEcosystem[typ]
	if !ok {
		return dep{}, fmt.Errorf("package URL type %q is not supported (use one of npm, pypi, golang, cargo, maven, gem, nuget, composer, pub, hex)", typ)
	}
	if typ == "maven" {
		name = strings.Replace(name, "/", ":", 1)
	}
	return dep{Ecosystem: eco, Name: name, Version: version, Source: p}, nil
}

func readCapped(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a directory; pass a lockfile path", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path) // #nosec G304 -- path is a lockfile the user named on the command line; read-only, regular-file and size checked above
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxLockfileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxLockfileBytes {
		return nil, fmt.Errorf("%s is larger than %d MiB; refusing to parse", path, maxLockfileBytes>>20)
	}
	return data, nil
}

// lockfileKind picks a parser from the file name.
func lockfileKind(path string) string {
	base := strings.ToLower(filepath.Base(path))
	switch {
	case base == "package-lock.json" || base == "npm-shrinkwrap.json":
		return "npm"
	case base == "go.sum":
		return "gosum"
	case base == "cargo.lock":
		return "cargo"
	case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
		return "requirements"
	}
	return ""
}

func parseLockfile(path string) ([]dep, []skippedDep, error) {
	kind := lockfileKind(path)
	if kind == "" {
		return nil, nil, fmt.Errorf("unsupported lockfile %q: supported names are package-lock.json, npm-shrinkwrap.json, go.sum, requirements*.txt, Cargo.lock, or a pkg: package URL list", filepath.Base(path))
	}
	data, err := readCapped(path)
	if err != nil {
		return nil, nil, err
	}
	var deps []dep
	var skipped []skippedDep
	switch kind {
	case "npm":
		deps, skipped, err = parseNpmLock(data)
	case "gosum":
		deps, err = parseGoSum(data)
	case "cargo":
		deps, skipped, err = parseCargoLock(data)
	case "requirements":
		deps, err = parseRequirements(data)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	for i := range deps {
		deps[i].Source = path
	}
	for i := range skipped {
		skipped[i].Source = path
	}
	return deps, skipped, nil
}

type npmLockV1Dep struct {
	Version      string                  `json:"version"`
	Dependencies map[string]npmLockV1Dep `json:"dependencies"`
}

func parseNpmLock(data []byte) ([]dep, []skippedDep, error) {
	var lock struct {
		Packages map[string]struct {
			Version string `json:"version"`
			Name    string `json:"name"`
			Link    bool   `json:"link"`
		} `json:"packages"`
		Dependencies map[string]npmLockV1Dep `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, nil, err
	}
	var out []dep
	var skipped []skippedDep
	if len(lock.Packages) > 0 {
		for key, p := range lock.Packages {
			if key == "" || p.Link || p.Version == "" {
				continue
			}
			idx := strings.LastIndex(key, "node_modules/")
			if idx < 0 {
				continue // workspace package, not an installed dependency
			}
			name := key[idx+len("node_modules/"):]
			if p.Name != "" {
				name = p.Name
			}
			realName, realVer, ok := resolveNpmDep(name, p.Version)
			if !ok {
				skipped = append(skipped, skippedDep{
					Name:    name,
					Version: p.Version,
					Reason:  "unsupported npm version spec (non-registry)",
				})
				if len(skipped) > maxLockfileDeps {
					return nil, nil, fmt.Errorf("lockfile lists more than %d skipped dependencies; refusing a partial scan", maxLockfileDeps)
				}
				continue
			}
			out = append(out, dep{Ecosystem: "npm", Name: realName, Version: realVer})
			if len(out) > maxLockfileDeps {
				return nil, nil, fmt.Errorf("lockfile lists more than %d dependencies; refusing a partial scan", maxLockfileDeps)
			}
		}
		sortSkipped(skipped)
		return out, skipped, nil
	}
	// Walk the v1 dependency tree iteratively so arbitrarily deep nesting
	// is fully scanned without recursion. Exceeding the dependency cap is an
	// error, never a silently partial scan.
	stack := []map[string]npmLockV1Dep{lock.Dependencies}
	for len(stack) > 0 {
		m := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for name, d := range m {
			if d.Version != "" {
				realName, realVer, ok := resolveNpmDep(name, d.Version)
				if ok {
					out = append(out, dep{Ecosystem: "npm", Name: realName, Version: realVer})
					if len(out) > maxLockfileDeps {
						return nil, nil, fmt.Errorf("lockfile lists more than %d dependencies; refusing a partial scan", maxLockfileDeps)
					}
				} else {
					skipped = append(skipped, skippedDep{
						Name:    name,
						Version: d.Version,
						Reason:  "unsupported npm version spec (non-registry)",
					})
					if len(skipped) > maxLockfileDeps {
						return nil, nil, fmt.Errorf("lockfile lists more than %d skipped dependencies; refusing a partial scan", maxLockfileDeps)
					}
				}
			}
			if len(d.Dependencies) > 0 {
				stack = append(stack, d.Dependencies)
			}
		}
	}
	sortSkipped(skipped)
	return out, skipped, nil
}

// resolveNpmDep unwraps npm alias specs ("npm:lodash@4.17.15" or
// "npm:@scope/pkg@1.2.3") into the real registry package name and version.
func resolveNpmDep(name, version string) (string, string, bool) {
	if spec, ok := strings.CutPrefix(version, "npm:"); ok {
		at := strings.LastIndex(spec, "@")
		if at <= 0 || at == len(spec)-1 {
			return "", "", false
		}
		realName := strings.TrimSpace(spec[:at])
		realVer := strings.TrimSpace(spec[at+1:])
		if realName == "" || !validNpmVersion(realVer) {
			return "", "", false
		}
		return realName, realVer, true
	}
	if !validNpmVersion(version) {
		return "", "", false
	}
	return name, version, true
}

func validNpmVersion(v string) bool {
	return v != "" && (v[0] >= '0' && v[0] <= '9')
}

func parseGoSum(data []byte) ([]dep, error) {
	var out []dep
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		version := strings.TrimSuffix(fields[1], "/go.mod")
		version = strings.TrimSuffix(version, "+incompatible")
		out = append(out, dep{Ecosystem: "Go", Name: fields[0], Version: version})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func parseCargoLock(data []byte) ([]dep, []skippedDep, error) {
	var out []dep
	var skipped []skippedDep
	var name, version, source string
	inPkg := false
	flush := func() error {
		defer func() {
			name, version, source = "", "", ""
		}()
		if !inPkg || name == "" || version == "" {
			return nil
		}
		if isCratesIOSource(source) {
			out = append(out, dep{Ecosystem: "crates.io", Name: name, Version: version})
			if len(out) > maxLockfileDeps {
				return fmt.Errorf("lockfile lists more than %d dependencies; refusing a partial scan", maxLockfileDeps)
			}
			return nil
		}
		skipped = append(skipped, skippedDep{
			Name:      name,
			Version:   version,
			DepSource: source,
			Reason:    cargoUnsupportedReason(source),
		})
		if len(skipped) > maxLockfileDeps {
			return fmt.Errorf("lockfile lists more than %d skipped dependencies; refusing a partial scan", maxLockfileDeps)
		}
		return nil
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			if err := flush(); err != nil {
				return nil, nil, err
			}
			header := line
			if i := strings.Index(header, "#"); i >= 0 {
				header = strings.TrimSpace(header[:i])
			}
			inPkg = header == "[[package]]"
			continue
		}
		if !inPkg {
			continue
		}
		if k, v, ok := tomlStringKV(line); ok {
			switch k {
			case "name":
				name = v
			case "version":
				version = v
			case "source":
				source = v
			}
		}
	}
	if err := flush(); err != nil {
		return nil, nil, err
	}
	if err := sc.Err(); err != nil {
		return nil, nil, err
	}
	sortSkipped(skipped)
	return out, skipped, nil
}

func isCratesIOSource(source string) bool {
	s := strings.TrimRight(strings.TrimSpace(source), "/")
	switch s {
	case "registry+https://github.com/rust-lang/crates.io-index",
		"registry+https://github.com/rust-lang/crates.io-index.git",
		"registry+https://index.crates.io",
		"sparse+https://index.crates.io":
		return true
	}
	return false
}

func cargoUnsupportedReason(source string) string {
	s := strings.TrimSpace(source)
	switch {
	case s == "":
		return "local/workspace Cargo package (no crates.io source)"
	case strings.HasPrefix(s, "git+"):
		return "Git Cargo dependency (not a crates.io registry package)"
	case strings.HasPrefix(s, "registry+"), strings.HasPrefix(s, "sparse+"):
		return "non-crates.io Cargo registry"
	default:
		return "unsupported Cargo source"
	}
}

func tomlStringKV(line string) (string, string, bool) {
	eq := strings.Index(line, "=")
	if eq <= 0 {
		return "", "", false
	}
	k := strings.TrimSpace(line[:eq])
	v := strings.TrimSpace(line[eq+1:])
	if len(v) < 2 {
		return "", "", false
	}
	switch v[0] {
	case '"':
		var b strings.Builder
		escaped := false
		for i := 1; i < len(v); i++ {
			c := v[i]
			if escaped {
				b.WriteByte(c)
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				rest := strings.TrimSpace(v[i+1:])
				if rest == "" || strings.HasPrefix(rest, "#") {
					return k, b.String(), true
				}
				return "", "", false
			}
			b.WriteByte(c)
		}
		return "", "", false
	case '\'':
		end := strings.IndexByte(v[1:], '\'')
		if end < 0 {
			return "", "", false
		}
		rest := strings.TrimSpace(v[end+2:])
		if rest == "" || strings.HasPrefix(rest, "#") {
			return k, v[1 : end+1], true
		}
		return "", "", false
	default:
		return "", "", false
	}
}

var pepNormalize = regexp.MustCompile(`[-_.]+`)

func parseRequirements(data []byte) ([]dep, error) {
	var out []dep
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if i := strings.Index(line, " #"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		if i := strings.Index(line, ";"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		eq := strings.Index(line, "==")
		if eq <= 0 {
			continue // only exact pins identify a version
		}
		name := strings.TrimSpace(line[:eq])
		version := strings.TrimSpace(strings.TrimPrefix(line[eq+2:], "="))
		if i := strings.Index(name, "["); i >= 0 {
			name = name[:i]
		}
		if i := strings.IndexFunc(version, func(r rune) bool { return unicode.IsSpace(r) || r == ',' }); i >= 0 {
			version = version[:i]
		}
		if name == "" || version == "" || strings.Contains(version, "*") {
			continue
		}
		name = strings.ToLower(pepNormalize.ReplaceAllString(name, "-"))
		out = append(out, dep{Ecosystem: "PyPI", Name: name, Version: version})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func sortDeps(deps []dep) {
	sort.Slice(deps, func(i, j int) bool {
		if deps[i].Source != deps[j].Source {
			return deps[i].Source < deps[j].Source
		}
		if deps[i].Ecosystem != deps[j].Ecosystem {
			return deps[i].Ecosystem < deps[j].Ecosystem
		}
		if deps[i].Name != deps[j].Name {
			return deps[i].Name < deps[j].Name
		}
		return deps[i].Version < deps[j].Version
	})
}

func sortSkipped(skipped []skippedDep) {
	sort.Slice(skipped, func(i, j int) bool {
		if skipped[i].Source != skipped[j].Source {
			return skipped[i].Source < skipped[j].Source
		}
		if skipped[i].Name != skipped[j].Name {
			return skipped[i].Name < skipped[j].Name
		}
		if skipped[i].Version != skipped[j].Version {
			return skipped[i].Version < skipped[j].Version
		}
		if skipped[i].DepSource != skipped[j].DepSource {
			return skipped[i].DepSource < skipped[j].DepSource
		}
		return skipped[i].Reason < skipped[j].Reason
	})
}

func sanitizeSkipped(skipped []skippedDep) []skippedDep {
	if len(skipped) == 0 {
		return nil
	}
	out := make([]skippedDep, len(skipped))
	for i, s := range skipped {
		out[i] = skippedDep{
			Source:    termSafe(s.Source),
			Name:      termSafe(s.Name),
			Version:   termSafe(s.Version),
			DepSource: termSafe(s.DepSource),
			Reason:    termSafe(s.Reason),
		}
	}
	return out
}
