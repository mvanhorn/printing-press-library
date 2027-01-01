// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"bufio"
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/musicbrainz/internal/client"

	"github.com/spf13/cobra"
)

var (
	isrcPattern   = regexp.MustCompile(`^[A-Z]{2}[A-Z0-9]{3}[0-9]{7}$`)
	iswcPattern   = regexp.MustCompile(`^T[0-9]{10}$`)
	discidPattern = regexp.MustCompile(`^[A-Za-z0-9._]{27}-$`)
)

type resolvedEntity struct {
	Type     string `json:"type"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Artist   string `json:"artist,omitempty"`
	Relation string `json:"relation,omitempty"`
}

type resolveResult struct {
	Input    string           `json:"input"`
	Kind     string           `json:"kind"`
	Query    string           `json:"query,omitempty"`
	Found    bool             `json:"found"`
	Entities []resolvedEntity `json:"entities"`
	Error    string           `json:"error,omitempty"`
}

// classifyIdentifier detects which MusicBrainz identifier family s belongs to
// and returns its normalized form.
func classifyIdentifier(s string) (kind, normalized string) {
	s = strings.TrimSpace(s)
	if isMBID(s) {
		return "mbid", strings.ToLower(s)
	}
	if u, err := url.Parse(s); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
		host := strings.ToLower(u.Host)
		if strings.Contains(host, "spotify.com") || strings.Contains(host, "discogs.com") || strings.Contains(host, "apple.com") || strings.Contains(host, "deezer.com") || strings.Contains(host, "tidal.com") {
			u.RawQuery, u.Fragment = "", ""
		}
		return "url", u.String()
	}
	if discidPattern.MatchString(s) {
		return "discid", s
	}
	compact := strings.ToUpper(strings.NewReplacer("-", "", ".", "", " ", "").Replace(s))
	if isrcPattern.MatchString(compact) {
		return "isrc", compact
	}
	if iswcPattern.MatchString(compact) {
		return "iswc", fmt.Sprintf("T-%s.%s.%s-%s", compact[1:4], compact[4:7], compact[7:10], compact[10:])
	}
	return "unknown", s
}

var mbidProbeOrder = []string{"artist", "release", "recording", "release-group", "work", "label", "area", "place", "event", "instrument", "series", "url", "genre"}

func resolveOne(ctx context.Context, c *client.Client, input, mbidType string) (resolveResult, error) {
	kind, norm := classifyIdentifier(input)
	out := resolveResult{Input: input, Kind: kind, Query: norm, Entities: []resolvedEntity{}}
	add := func(t string, m mbObject, relation string) {
		if str(m, "id") == "" {
			// Never report a relation whose target object could not be read.
			return
		}
		name := str(m, "name")
		if name == "" {
			name = str(m, "title")
		}
		if name == "" {
			name = str(m, "resource")
		}
		out.Entities = append(out.Entities, resolvedEntity{Type: t, ID: str(m, "id"), Name: name, Artist: artistCreditString(m), Relation: relation})
	}
	var err error
	switch kind {
	case "isrc":
		var res mbObject
		if res, err = mbGetObject(ctx, c, "/isrc/"+norm, map[string]string{"inc": "artist-credits"}); err == nil {
			for _, r := range objs(res, "recordings") {
				add("recording", r, "")
			}
		}
	case "iswc":
		var res mbObject
		if res, err = mbGetObject(ctx, c, "/iswc/"+norm, nil); err == nil {
			for _, w := range objs(res, "works") {
				add("work", w, "")
			}
		}
	case "discid":
		var res mbObject
		if res, err = mbGetObject(ctx, c, "/discid/"+norm, map[string]string{"inc": "artist-credits", "cdstubs": "no"}); err == nil {
			for _, r := range objs(res, "releases") {
				add("release", r, "")
			}
		}
	case "url":
		var res mbObject
		urlInc := "artist-rels+release-rels+release-group-rels+recording-rels+label-rels+work-rels+place-rels+event-rels"
		res, err = mbGetObject(ctx, c, "/url", map[string]string{"resource": norm, "inc": urlInc})
		if err != nil && isNotFound(err) {
			// MusicBrainz matches URLs exactly; retry once with the www.
			// prefix toggled, the most common stored-vs-pasted mismatch.
			if alt := toggleWWW(norm); alt != "" {
				if altRes, altErr := mbGetObject(ctx, c, "/url", map[string]string{"resource": alt, "inc": urlInc}); altErr == nil {
					res, err, out.Query = altRes, nil, alt
				}
			}
		}
		if err == nil {
			for _, rel := range objs(res, "relations") {
				add(strings.ReplaceAll(str(rel, "target-type"), "_", "-"), relationTarget(rel), str(rel, "type"))
			}
		}
	case "mbid":
		types := mbidProbeOrder
		if mbidType != "" {
			types = []string{mbidType}
		}
		for _, t := range types {
			var res mbObject
			res, err = mbGetObject(ctx, c, "/"+t+"/"+norm, nil)
			if err == nil {
				add(t, res, "")
				break
			}
			if !isNotFound(err) {
				break
			}
		}
	default:
		out.Error = "unrecognized identifier: expected an MBID, ISRC, ISWC, disc ID or http(s) URL"
		return out, nil
	}
	if err != nil {
		if isNotFound(err) {
			out.Error = "not found in MusicBrainz"
			return out, nil
		}
		return out, err
	}
	out.Found = len(out.Entities) > 0
	return out, nil
}

func newNovelResolveCmd(flags *rootFlags) *cobra.Command {
	var fromStdin bool
	var mbidType string

	cmd := &cobra.Command{
		Use:   "resolve [identifier...]",
		Short: "Turn any ISRC, ISWC, disc ID, MBID or external URL into MusicBrainz entities.",
		Long: strings.Trim(`
Use this command when you already hold an identifier (ISRC, ISWC, disc ID, MBID or
external URL). Do NOT use it for free-text artist/title lookups; use 'match'
instead. Do NOT use it to get external IDs for a known MBID; use 'xref' instead.

The identifier type is detected automatically. Bare MBIDs are probed across
entity types unless --type is given. Pass several identifiers, or --stdin with
one per line; calls are paced at MusicBrainz's 1 request/second limit.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli resolve GBAYE9701376
  musicbrainz-pp-cli resolve https://radiohead.com/ T-010.257.771-8 --agent
  cat isrcs.txt | musicbrainz-pp-cli resolve --stdin --json`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "identifier=GBAYE9701376"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "resolve")
			}
			inputs := append([]string{}, args...)
			if fromStdin {
				sc := bufio.NewScanner(cmd.InOrStdin())
				for sc.Scan() {
					if line := strings.TrimSpace(sc.Text()); line != "" && !strings.HasPrefix(line, "#") {
						inputs = append(inputs, line)
					}
				}
				if err := sc.Err(); err != nil {
					return fmt.Errorf("reading stdin: %w", err)
				}
			}
			if len(inputs) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("at least one identifier is required (or --stdin)"))
			}
			if mbidType != "" && !containsFold(mbidProbeOrder, mbidType) {
				return usageErr(fmt.Errorf("--type must be one of %s", strings.Join(mbidProbeOrder, ", ")))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			// --timeout bounds each identifier, not the whole batch, and one failed
			// lookup is recorded on its row instead of discarding resolved rows.
			results := make([]resolveResult, 0, len(inputs))
			var firstErr error
			for _, in := range inputs {
				ctx, cancel := boundCtx(cmd.Context(), flags)
				r, err := resolveOne(ctx, c, in, strings.ToLower(mbidType))
				cancel()
				if err != nil {
					if cmd.Context().Err() != nil {
						return cmd.Context().Err()
					}
					if len(inputs) == 1 {
						return classifyAPIError(cmd.OutOrStdout(), err, flags)
					}
					if firstErr == nil {
						firstErr = err
					}
					r.Error = err.Error()
				}
				results = append(results, r)
			}
			found := 0
			for _, r := range results {
				if r.Found {
					found++
				}
			}
			view := map[string]any{"count": len(results), "found": found, "results": results}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), view, flags); err != nil {
					return err
				}
			} else {
				rows := make([]map[string]any, 0)
				for _, r := range results {
					if len(r.Entities) == 0 {
						rows = append(rows, map[string]any{"input": r.Input, "kind": r.Kind, "type": "", "id": "", "name": r.Error})
					}
					for _, e := range r.Entities {
						rows = append(rows, map[string]any{"input": r.Input, "kind": r.Kind, "type": e.Type, "id": e.ID, "name": e.Name})
					}
				}
				if err := printAutoTable(cmd.OutOrStdout(), rows); err != nil {
					return err
				}
			}
			if firstErr != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: some identifiers failed to resolve: %v\n", firstErr)
			}
			if len(results) == 1 && !results[0].Found {
				if results[0].Kind == "unknown" {
					return usageErr(fmt.Errorf("%s", results[0].Error))
				}
				return notFoundErr(fmt.Errorf("%s: %s", results[0].Input, results[0].Error))
			}
			if found == 0 && firstErr != nil {
				// Nothing resolved and at least one lookup errored (network down, 503s): not a success.
				return classifyAPIErrorOnly(firstErr)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&fromStdin, "stdin", false, "Read identifiers from stdin, one per line")
	cmd.Flags().StringVar(&mbidType, "type", "", "Entity type for bare MBIDs (artist, release, recording, ...) to skip probing")
	return cmd
}

// toggleWWW returns raw with a leading "www." host prefix added or removed, or
// "" when raw is not a parseable URL.
func toggleWWW(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(u.Host), "www.") {
		u.Host = u.Host[4:]
	} else {
		u.Host = "www." + u.Host
	}
	return u.String()
}

// relationTarget returns a relation's nested target object. MusicBrainz JSON
// names it after target-type, which uses underscores ("release_group"); the
// hyphenated spelling is accepted too so a format change cannot yield empty IDs.
func relationTarget(rel mbObject) mbObject {
	t := str(rel, "target-type")
	for _, key := range []string{t, strings.ReplaceAll(t, "-", "_"), strings.ReplaceAll(t, "_", "-")} {
		if m := obj(rel, key); m != nil {
			return m
		}
	}
	return nil
}
