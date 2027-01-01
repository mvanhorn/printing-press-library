// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type memberRow struct {
	Name        string   `json:"name"`
	ID          string   `json:"id"`
	Instruments []string `json:"instruments"`
	Begin       string   `json:"begin,omitempty"`
	End         string   `json:"end,omitempty"`
	Current     bool     `json:"current"`
	Original    bool     `json:"original"`
}

type membersView struct {
	Artist   map[string]string `json:"artist"`
	Members  []memberRow       `json:"members"`
	MemberOf []memberRow       `json:"member_of"`
}

func newNovelMembersCmd(flags *rootFlags) *cobra.Command {
	var currentOnly bool

	cmd := &cobra.Command{
		Use:   "members [artist]",
		Short: "List a band's members over time with instruments and active dates.",
		Long: strings.Trim(`
Use this command for the lineup of a group over time. Do NOT use it for who played
on a specific track or album; use 'credits' instead.

Pass a group name or MBID. For a person, member_of lists the groups they belong
to instead.`, "\n"),
		Example: strings.Trim(`
  musicbrainz-pp-cli members radiohead
  musicbrainz-pp-cli members "the beatles" --current --agent`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "artist=radiohead"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "members")
			}
			if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("artist name or MBID is required"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			id, _, err := resolveEntityID(ctx, c, "artist", args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			artist, err := mbGetObject(ctx, c, "/artist/"+id, map[string]string{"inc": "artist-rels"})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			members := make([]memberRow, 0)
			memberOf := make([]memberRow, 0)
			for _, rel := range objs(artist, "relations") {
				if str(rel, "type") != "member of band" {
					continue
				}
				a := obj(rel, "artist")
				ended, _ := rel["ended"].(bool)
				instruments, original := splitMemberAttributes(strs(rel, "attributes"))
				row := memberRow{
					Name: str(a, "name"), ID: str(a, "id"), Instruments: instruments,
					Begin: str(rel, "begin"), End: str(rel, "end"), Current: !ended, Original: original,
				}
				if currentOnly && !row.Current {
					continue
				}
				if str(rel, "direction") == "backward" {
					members = mergeMember(members, row)
				} else {
					memberOf = mergeMember(memberOf, row)
				}
			}
			byBegin := func(rows []memberRow) {
				sort.SliceStable(rows, func(i, j int) bool {
					if rows[i].Begin == rows[j].Begin {
						return rows[i].Name < rows[j].Name
					}
					if rows[i].Begin == "" {
						return false
					}
					if rows[j].Begin == "" {
						return true
					}
					return rows[i].Begin < rows[j].Begin
				})
			}
			byBegin(members)
			byBegin(memberOf)
			view := membersView{
				Artist:  map[string]string{"id": id, "name": str(artist, "name"), "type": str(artist, "type")},
				Members: members, MemberOf: memberOf,
			}
			rows := members
			if len(rows) == 0 {
				rows = memberOf
			}
			return emitRows(cmd, flags, view, rows)
		},
	}
	cmd.Flags().BoolVar(&currentOnly, "current", false, "Only show current (not ended) memberships")
	return cmd
}

// mergeMember folds one "member of band" relation into rows. MusicBrainz
// stores a separate relation per instrument or period, so rows for the same
// person are merged: instruments are unioned, the earliest begin and latest
// end are kept, and the person is current if any relation is still open.
func mergeMember(rows []memberRow, row memberRow) []memberRow {
	for i := range rows {
		if rows[i].ID != row.ID {
			continue
		}
		for _, inst := range row.Instruments {
			if !containsFold(rows[i].Instruments, inst) {
				rows[i].Instruments = append(rows[i].Instruments, inst)
			}
		}
		if row.Original {
			rows[i].Original = true
		}
		if row.Begin != "" && (rows[i].Begin == "" || row.Begin < rows[i].Begin) {
			rows[i].Begin = row.Begin
		}
		if row.Current {
			rows[i].Current, rows[i].End = true, ""
		} else if !rows[i].Current && row.End > rows[i].End {
			rows[i].End = row.End
		}
		sort.Strings(rows[i].Instruments)
		return rows
	}
	insts := append([]string{}, row.Instruments...)
	sort.Strings(insts)
	row.Instruments = insts
	return append(rows, row)
}

// splitMemberAttributes separates the "original" (original member) flag that
// MusicBrainz stores alongside instrument and vocal attributes on a "member of
// band" relation, so it is reported as a boolean instead of an instrument.
func splitMemberAttributes(attrs []string) ([]string, bool) {
	instruments := make([]string, 0, len(attrs))
	original := false
	for _, a := range attrs {
		if strings.EqualFold(strings.TrimSpace(a), "original") {
			original = true
			continue
		}
		instruments = append(instruments, a)
	}
	return instruments, original
}
