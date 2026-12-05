// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/rubygems/internal/cliutil"
)

type lockedGem struct {
	Name    string
	Version string
}

// lockedGemSkip records specs from non-RubyGems.org sources.
type lockedGemSkip struct {
	Name   string `json:"name"`
	Remote string `json:"remote"`
}

type lockfileRow struct {
	Name                 string `json:"name"`
	Locked               string `json:"locked"`
	LockedPlatform       string `json:"locked_platform,omitempty"`
	Latest               string `json:"latest"`
	Outdated             bool   `json:"outdated"`
	MajorsBehind         int    `json:"majors_behind"`
	LockedReleasedAt     string `json:"locked_released_at"`
	LatestReleasedAt     string `json:"latest_released_at"`
	LockedAgeDays        int    `json:"locked_age_days"`
	DaysSinceLastRelease int    `json:"days_since_last_release"`
	Yanked               bool   `json:"yanked"`
}

type lockfileReport struct {
	Source             string           `json:"source"`
	GemsInSource       int              `json:"gems_in_source"`
	Checked            int              `json:"checked"`
	Outdated           int              `json:"outdated"`
	Yanked             int              `json:"yanked"`
	Gems               []lockfileRow    `json:"gems"`
	SkippedNonRubyGems []lockedGemSkip  `json:"skipped_non_rubygems,omitempty"`
	Note               string           `json:"note,omitempty"`
	FetchFailures      []rgFetchFailure `json:"fetch_failures,omitempty"`
}

// lockSpecLine matches a top-level spec entry ("    name (version)") inside a
// GEM specs block. Dependency lines are indented six spaces and skipped.
var lockSpecLine = regexp.MustCompile(`^    ([A-Za-z0-9_.\-]+) \(([^)]+)\)\s*$`)

// lockPlatformSuffix strips a platform suffix such as "-x86_64-linux" or
// "-arm64-darwin" from a locked version.
var lockPlatformSuffix = regexp.MustCompile(`^([0-9][0-9A-Za-z.]*?)-(?:x86|x64|arm|aarch|universal|java|mswin|mingw|i[3-6]86|darwin|linux|x86_64|wasm)[A-Za-z0-9_\-.]*$`)

// parseGemfileLock returns the gems from every GEM section's specs block whose
// remote is rubygems.org, plus the specs skipped because they come from
// another gem server. GIT and PATH sources are ignored entirely.
func parseGemfileLock(r io.Reader) ([]lockedGem, []lockedGemSkip, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	inGem, inSpecs := false, false
	remote := ""
	seen := map[string]bool{}
	out := []lockedGem{}
	skipped := []lockedGemSkip{}
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line != "" && !strings.HasPrefix(line, " ") {
			inGem = line == "GEM"
			inSpecs = false
			remote = ""
			continue
		}
		if !inGem {
			continue
		}
		if strings.TrimSpace(line) == "specs:" {
			inSpecs = true
			continue
		}
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") {
			inSpecs = false // another key such as "  remote:"
			if r, ok := strings.CutPrefix(strings.TrimSpace(line), "remote:"); ok {
				remote = strings.TrimSpace(r)
			}
			continue
		}
		if !inSpecs {
			continue
		}
		m := lockSpecLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		// Keep the platform suffix: each locked platform build is checked on
		// its own so a yanked x86_64-linux build is not hidden by a surviving
		// ruby build of the same number.
		version := m[2]
		key := m[1] + " " + version
		if seen[key] {
			continue
		}
		seen[key] = true
		if remote != "" && !isRubyGemsRemote(remote) {
			skipped = append(skipped, lockedGemSkip{Name: m[1], Remote: remote})
			continue
		}
		out = append(out, lockedGem{Name: m[1], Version: version})
	}
	if err := sc.Err(); err != nil {
		return nil, nil, fmt.Errorf("reading lockfile: %w", err)
	}
	return out, skipped, nil
}

// isRubyGemsRemote reports whether a Gemfile.lock GEM remote points at the
// public RubyGems registry (rubygems.org or one of its subdomains such as the
// compact index host). Only the remote string is inspected; no request is made.
func isRubyGemsRemote(remote string) bool {
	u, err := url.Parse(strings.TrimSpace(remote))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return false
	}
	if p := strings.Trim(u.Path, "/"); p != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "rubygems.org" || strings.HasSuffix(host, ".rubygems.org")
}

// parseGemList parses "name@version,name2@version2".
func parseGemList(s string) ([]lockedGem, error) {
	out := []lockedGem{}
	for _, tok := range strings.Split(s, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		name, version, ok := strings.Cut(tok, "@")
		if !ok || name == "" || version == "" {
			return nil, fmt.Errorf("--gems entry %q must be name@version", tok)
		}
		out = append(out, lockedGem{Name: name, Version: version})
	}
	return out, nil
}

func checkLockedGem(g lockedGem, versions []rgVersion, now time.Time) lockfileRow {
	row := lockfileRow{Name: g.Name, Locked: g.Version, LockedAgeDays: -1, DaysSinceLastRelease: -1}
	found := false
	for _, v := range versions {
		// A locked platform gem reads "1.17.0-ppc64le-linux"; match it against
		// the API's own platform field so every platform is covered.
		// A plain locked version matches only the ruby (source) build.
		plain := v.Number == g.Version && (v.Platform == "" || v.Platform == "ruby")
		if plain || (v.Platform != "" && v.Platform != "ruby" && v.Number+"-"+v.Platform == g.Version) {
			if v.Number != g.Version {
				row.Locked = v.Number
				row.LockedPlatform = v.Platform
			}
			if !found {
				row.LockedReleasedAt = v.CreatedAt
				row.LockedAgeDays = rgDaysSince(v.CreatedAt, now)
			}
			found = true
		}
	}
	row.Yanked = !found
	locked := row.Locked
	if !found {
		if pm := lockPlatformSuffix.FindStringSubmatch(g.Version); pm != nil {
			locked = pm[1] // compare the release number, not the platform suffix
		}
	}
	if latest, ok := rgLatestRelease(versions); ok {
		row.Latest = latest.Number
		row.LatestReleasedAt = latest.CreatedAt
		row.DaysSinceLastRelease = rgDaysSince(latest.CreatedAt, now)
		row.Outdated = rgCompareVersions(locked, latest.Number) < 0
		if lm, gm := rgMajor(latest.Number), rgMajor(locked); lm >= 0 && gm >= 0 && lm > gm {
			row.MajorsBehind = lm - gm
		}
	}
	return row
}

func newNovelLockfileCheckCmd(flags *rootFlags) *cobra.Command {
	var limit, staleDays int
	var gemsFlag string
	var outdatedOnly bool
	cmd := &cobra.Command{
		Use:   "check [Gemfile.lock]",
		Short: "Audit every gem in a Gemfile.lock: locked vs latest version, release ages, majors behind and yanked versions",
		Long: `Use this command to audit every gem in a Gemfile.lock at once. Do NOT use it for a single gem's deep profile with owners and attestations; use 'health' instead.

Parses the GEM specs of a Gemfile.lock (GIT and PATH sources are skipped) or a
--gems list of name@version pairs, then fetches each gem's version history
(one request per gem, at most --limit gems, 10 requests per second). A locked
version missing from the published version list is reported as yanked.`,
		Example: strings.Trim(`
  rubygems-pp-cli lockfile check --gems rack@3.1.8,rake@13.0.6 --agent
  rubygems-pp-cli lockfile check Gemfile.lock --limit 50
  rubygems-pp-cli lockfile check Gemfile.lock --outdated-only --stale-days 730`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--gems=rack@3.1.8,rake@13.0.6"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if limit < 1 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--limit must be at least 1")))
			}
			if staleDays < 0 {
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("--stale-days must not be negative")))
			}
			var gems []lockedGem
			var skipped []lockedGemSkip
			source := ""
			switch {
			case gemsFlag != "" && len(args) > 0:
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("pass either a Gemfile.lock path or --gems, not both")))
			case gemsFlag != "":
				parsed, err := parseGemList(gemsFlag)
				if err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(err))
				}
				gems, source = parsed, "--gems"
			case len(args) > 0:
				f, err := os.Open(filepath.Clean(args[0])) // #nosec G304 -- reading the user-named lockfile is the command's purpose
				if err != nil {
					return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("opening lockfile: %w", err)))
				}
				var perr error
				gems, skipped, perr = parseGemfileLock(f)
				_ = f.Close()
				if perr != nil {
					return dryRunValidationErr(cmd, flags, usageErr(perr))
				}
				source = args[0]
			default:
				if dryRunOK(flags) && requiredInputWaived() {
					return writeDryRun(cmd.OutOrStdout(), flags, "lockfile check")
				}
				_ = cmd.Usage()
				return dryRunValidationErr(cmd, flags, usageErr(fmt.Errorf("a Gemfile.lock path or --gems is required")))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lockfile check")
			}
			if cliutil.IsDogfoodEnv() && limit > 10 {
				limit = 10
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			now := time.Now().UTC()
			toCheck := len(gems)
			if toCheck > limit {
				toCheck = limit
			}
			rep := lockfileReport{Source: source, GemsInSource: len(gems), Gems: []lockfileRow{}, SkippedNonRubyGems: skipped}
			history := map[string][]rgVersion{} // one versions fetch per gem name, even with several locked platforms
			failedHistory := map[string]error{}
			attempted := 0
			succeeded := 0
			var canceledErr error
			var firstErr error
			for i, g := range gems {
				if i >= limit {
					break
				}
				if ctx.Err() != nil {
					canceledErr = ctx.Err()
					rep.Note = fmt.Sprintf("stopped after %d of %d gems: %v", succeeded, toCheck, canceledErr)
					break
				}
				attempted++
				versions, cached := history[g.Name]
				if !cached {
					if prevErr, failed := failedHistory[g.Name]; failed {
						rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: g.Name + " " + g.Version, Error: prevErr.Error()})
						continue
					}
					if err := rgGet(ctx, c, rgVersionsPath(g.Name), nil, &versions); err != nil {
						if firstErr == nil {
							firstErr = err
						}
						failedHistory[g.Name] = err
						rep.FetchFailures = append(rep.FetchFailures, rgFetchFailure{Target: g.Name + " " + g.Version, Error: err.Error()})
						if cerr := rgContextCancelErr(ctx, err); cerr != nil {
							canceledErr = cerr
							rep.Note = fmt.Sprintf("stopped after %d of %d gems: %v", succeeded, toCheck, canceledErr)
							break
						}
						continue
					}
					history[g.Name] = versions
				}
				succeeded++
				row := checkLockedGem(g, versions, now)
				if row.Outdated {
					rep.Outdated++
				}
				if row.Yanked {
					rep.Yanked++
				}
				if outdatedOnly && !row.Outdated && !row.Yanked && (row.DaysSinceLastRelease < 0 || row.DaysSinceLastRelease <= staleDays) {
					continue
				}
				rep.Gems = append(rep.Gems, row)
			}
			rep.Checked = succeeded
			sort.SliceStable(rep.Gems, func(i, j int) bool {
				if rep.Gems[i].MajorsBehind != rep.Gems[j].MajorsBehind {
					return rep.Gems[i].MajorsBehind > rep.Gems[j].MajorsBehind
				}
				return rep.Gems[i].Name < rep.Gems[j].Name
			})
			if rep.Note == "" && rep.GemsInSource > attempted {
				rep.Note = fmt.Sprintf("checked %d of %d gems; raise --limit to check the rest", attempted, rep.GemsInSource)
			}
			if len(rep.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d gem lookups failed; counts cover the remaining %d\n", len(rep.FetchFailures), attempted, succeeded)
			}
			var printErr error
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				printErr = printJSONFiltered(cmd.OutOrStdout(), rep, flags)
			} else {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s: checked %d of %d gems, %d outdated, %d yanked\n", terminalText(w, source), rep.Checked, rep.GemsInSource, rep.Outdated, rep.Yanked)
				if len(rep.Gems) == 0 {
					if toCheck > 0 && succeeded == 0 {
						fmt.Fprintf(w, "All %d gem lookups failed; see fetch_failures in --json output.\n", len(rep.FetchFailures))
					} else {
						fmt.Fprintln(w, "No gems to report.")
					}
				} else {
					for _, r := range rep.Gems {
						mark := ""
						if r.Yanked {
							mark = " YANKED"
						}
						fmt.Fprintf(w, "  %-32s %-12s -> %-12s majors behind %d, latest released %d days ago%s\n", terminalText(w, r.Name), terminalText(w, r.Locked), terminalText(w, r.Latest), r.MajorsBehind, r.DaysSinceLastRelease, mark)
					}
				}
				if rep.Note != "" {
					fmt.Fprintln(w, "note: "+terminalText(w, rep.Note))
				}
			}
			if printErr != nil {
				return printErr
			}
			if canceledErr != nil {
				return classifyAPIErrorOnly(fmt.Errorf("lockfile check interrupted after %d of %d gems: %w", succeeded, toCheck, canceledErr))
			}
			if toCheck > 0 && succeeded == 0 {
				return classifyAPIErrorOnly(fmt.Errorf("lockfile check failed: all %d gem lookups failed: %w", len(rep.FetchFailures), firstErr))
			}
			return nil
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 200, "Maximum gems to check (each is one request)")
	cmd.Flags().StringVar(&gemsFlag, "gems", "", "Check name@version pairs instead of a lockfile, comma separated (e.g. rack@3.1.8,rake@13.0.6)")
	cmd.Flags().BoolVar(&outdatedOnly, "outdated-only", false, "Only list gems that are outdated, yanked, or have had no release in --stale-days")
	cmd.Flags().IntVar(&staleDays, "stale-days", 365, "With --outdated-only, also list gems whose latest release is older than this many days")
	return cmd
}
