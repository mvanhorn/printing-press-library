// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

type xrefLink struct {
	Type       string `json:"type"`
	Service    string `json:"service"`
	URL        string `json:"url"`
	ExternalID string `json:"external_id,omitempty"`
}

type xrefView struct {
	Entity string `json:"entity"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	// IDs holds the first ID per service; services without an extractable
	// ID (official site, Bandcamp, Songkick...) carry the link URL instead.
	IDs map[string]string `json:"ids"`
	// ExtraIDs lists further IDs for services linked more than once, so a
	// second Deezer or official-site link is not dropped from the summary.
	ExtraIDs map[string][]string `json:"extra_ids,omitempty"`
	Links    []xrefLink          `json:"links"`
}

var xrefEntities = []string{"artist", "release", "release-group", "recording", "label", "work", "place", "event", "area", "instrument", "series"}

func newNovelXrefCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "xref [entity] [mbid-or-name]",
		Short: "Get Wikidata, Discogs, Spotify, AllMusic, Bandcamp and official-site IDs for an entity.",
		Long: strings.Trim(`
Use this command to get external IDs and links for an entity you already
identified. Do NOT use it to turn an external URL into an MBID; use 'resolve'
instead.

Entity is one of artist, release, release-group, recording, label, work, place,
event, area, instrument or series. A name is resolved with a one-result search.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli xref artist a74b1b7f-71a5-4011-9441-d0b5e4122711
  musicbrainz-pp-cli xref label parlophone --agent --select ids`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "entity=artist;mbid-or-name=a74b1b7f-71a5-4011-9441-d0b5e4122711"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "xref")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("usage: xref <entity> <mbid-or-name>"))
			}
			entity := strings.ToLower(strings.TrimSpace(args[0]))
			if !containsFold(xrefEntities, entity) {
				return usageErr(fmt.Errorf("entity must be one of %s, got %q", strings.Join(xrefEntities, ", "), args[0]))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			id, _, err := resolveEntityID(ctx, c, entity, strings.Join(args[1:], " "))
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			res, err := mbGetObject(ctx, c, "/"+entity+"/"+id, map[string]string{"inc": "url-rels"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			view := xrefView{Entity: entity, ID: id, Name: str(res, "name"), IDs: map[string]string{}, Links: []xrefLink{}}
			if view.Name == "" {
				view.Name = str(res, "title")
			}
			for _, rel := range objs(res, "relations") {
				if str(rel, "target-type") != "url" {
					continue
				}
				resource := str(obj(rel, "url"), "resource")
				service, extID := externalService(resource)
				if service == "" && str(rel, "type") == "official homepage" {
					service = "official"
				}
				view.Links = append(view.Links, xrefLink{Type: str(rel, "type"), Service: service, URL: resource, ExternalID: extID})
				if service != "" {
					val := extID
					if val == "" {
						val = resource
					}
					if first, exists := view.IDs[service]; !exists {
						view.IDs[service] = val
					} else if first != val && !containsFold(view.ExtraIDs[service], val) {
						if view.ExtraIDs == nil {
							view.ExtraIDs = map[string][]string{}
						}
						view.ExtraIDs[service] = append(view.ExtraIDs[service], val)
					}
				}
			}
			return emitRows(cmd, flags, view, view.Links)
		},
	}
	return cmd
}
