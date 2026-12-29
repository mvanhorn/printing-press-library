// Copyright 2026 praburajasekaran and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/mvanhorn/printing-press-library/library/social-and-messaging/meetup/internal/meetup"
)

func init() {
	registerNovelCommand(registerMeetupCommands)
}

func registerMeetupCommands(root *cobra.Command, flags *rootFlags) {
	// Hide raw OpenAPI-stubbed gql-ext-* commands so the public CLI and MCP surface
	// expose clean, agent-native Meetup commands.
	for _, c := range root.Commands() {
		if strings.HasPrefix(c.Name(), "gql-ext-") {
			c.Hidden = true
		}
	}

	addNovelCommandIfAbsent(root, newMeetupEventsCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupGroupsCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupAgendaCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupSyncCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupWatchCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupLocalCmd(flags))
	addNovelCommandIfAbsent(root, newMeetupICSCmd(flags))
}

func newMeetupClient(flags *rootFlags) *meetup.Client {
	var timeout time.Duration
	if flags != nil {
		timeout = flags.timeout
	}
	return meetup.NewClientWithTimeout(timeout)
}

func emitDryRunPreview(cmd *cobra.Command, flags *rootFlags, action string, details map[string]any) error {
	payload := map[string]any{
		"dry_run": true,
		"action":  action,
		"details": details,
	}
	if flags != nil && flags.asJSON {
		return writeMeetupJSON(cmd.OutOrStdout(), payload, flags)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "[dry-run] %s: %v (no network call or write performed)\n", action, details)
	return nil
}

func parseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func writeMeetupJSON(w io.Writer, v any, flags *rootFlags) error {
	if flags != nil && flags.compact {
		enc := json.NewEncoder(w)
		return enc.Encode(v)
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func printEventsTable(w io.Writer, events []meetup.Event) {
	if len(events) == 0 {
		fmt.Fprintln(w, "No matching Meetup events found.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "DATE\tID\tTYPE\tEVENT\tGROUP\tVENUE\tURL")
	for _, e := range events {
		dt := e.DateTime
		if t, err := time.Parse(time.RFC3339, e.DateTime); err == nil {
			dt = t.Format("2006-01-02 15:04")
		}
		gName := ""
		if e.Group != nil {
			gName = e.Group.Name
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			dt,
			e.ID,
			e.EventType,
			truncateCol(e.Title, 44),
			truncateCol(gName, 24),
			truncateCol(e.VenueSummary(), 32),
			e.EventURL,
		)
	}
	_ = tw.Flush()
}

func printGroupsTable(w io.Writer, groups []meetup.Group) {
	if len(groups) == 0 {
		fmt.Fprintln(w, "No matching Meetup groups found.")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "URLNAME\tNAME\tCITY\tCATEGORY\tURL")
	for _, g := range groups {
		cat := ""
		if g.TopicCategory != nil {
			cat = g.TopicCategory.Name
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n",
			g.URLName,
			truncateCol(g.Name, 36),
			g.City,
			cat,
			g.URL,
		)
	}
	_ = tw.Flush()
}

func truncateCol(s string, max int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\t", " ")
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 1 {
		return string(runes[:max])
	}
	return string(runes[:max-1]) + "…"
}

func newMeetupEventsCmd(flags *rootFlags) *cobra.Command {
	eventsCmd := &cobra.Command{
		Use:   "events",
		Short: "Search and inspect public Meetup events",
		Long:  "Search upcoming public Meetup events by keyword/city/date and inspect full event details via Meetup's public GraphQL API (no auth required).",
	}

	var (
		query    string
		city     string
		lat      float64
		lon      float64
		radius   int
		inPerson bool
		online   bool
		days     int
		fromDate string
		toDate   string
		limit    int
		exclude  string
		strict   bool
		category string
	)

	searchCmd := &cobra.Command{
		Use:         "search",
		Short:       "Search upcoming public Meetup events by keyword and location",
		Example:     "  meetup-pp-cli events search --query founders --city Chennai --in-person --strict --days 21 --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if strings.TrimSpace(query) == "" {
				return fmt.Errorf("--query is required (e.g. --query founders)")
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "events search", map[string]any{
					"endpoint":  meetup.DefaultEndpoint,
					"query":     query,
					"city":      city,
					"lat":       lat,
					"lon":       lon,
					"in_person": inPerson,
					"online":    online,
					"strict":    strict,
					"category":  category,
					"days":      days,
				})
			}
			c := newMeetupClient(flags)
			eventType := ""
			if inPerson && !online {
				eventType = "PHYSICAL"
			} else if online && !inPerson {
				eventType = "ONLINE"
			}
			startRange := fromDate
			endRange := toDate
			if days > 0 {
				now := time.Now()
				if startRange == "" {
					startRange = now.Format(time.RFC3339)
				}
				if endRange == "" {
					endRange = now.AddDate(0, 0, days).Format(time.RFC3339)
				}
			}

			events, geo, err := c.SearchEvents(cmd.Context(), meetup.SearchEventsParams{
				Query:          query,
				City:           city,
				Lat:            lat,
				Lon:            lon,
				Radius:         radius,
				EventType:      eventType,
				StartDateRange: startRange,
				EndDateRange:   endRange,
				Limit:          limit,
			})
			if err != nil {
				return err
			}

			excludes := parseCSVList(exclude)
			categories := parseCSVList(category)
			filtered := make([]meetup.Event, 0, len(events))
			for _, e := range events {
				if inPerson && meetup.IsLikelyOnline(e) {
					continue
				}
				if strict && !meetup.MatchesQueryStrict(e, query) {
					continue
				}
				if !meetup.MatchesCategories(e, categories) {
					continue
				}
				if meetup.MatchesExclude(e, excludes) {
					continue
				}
				filtered = append(filtered, e)
			}

			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), map[string]any{
					"query":  query,
					"center": geo,
					"count":  len(filtered),
					"events": filtered,
				}, flags)
			}
			printEventsTable(cmd.OutOrStdout(), filtered)
			return nil
		},
	}
	searchCmd.Flags().StringVar(&query, "query", "", "Search keyword (required)")
	searchCmd.Flags().StringVar(&city, "city", "", "City name to search near (e.g. Chennai, San Francisco)")
	searchCmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees")
	searchCmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees")
	searchCmd.Flags().IntVar(&radius, "radius", 25, "Search radius in miles")
	searchCmd.Flags().BoolVar(&inPerson, "in-person", false, "Only return in-person events (also filters fake-physical online/Zoom events)")
	searchCmd.Flags().BoolVar(&online, "online", false, "Only return online events")
	searchCmd.Flags().IntVar(&days, "days", 0, "Limit to events within the next N days")
	searchCmd.Flags().StringVar(&fromDate, "from", "", "Start date/time (RFC3339)")
	searchCmd.Flags().StringVar(&toDate, "to", "", "End date/time (RFC3339)")
	searchCmd.Flags().IntVar(&limit, "limit", 20, "Maximum number of events (1-50)")
	searchCmd.Flags().StringVar(&exclude, "exclude", "", "Comma-separated keywords to exclude from title/group")
	searchCmd.Flags().BoolVar(&strict, "strict", false, "Require the query keyword to appear in event title, description, or group (drops Meetup fuzzy backfill)")
	searchCmd.Flags().StringVar(&category, "category", "", "Comma-separated Meetup group topic categories to include (e.g. 'Career & Business,Technology')")

	getCmd := &cobra.Command{
		Use:         "get <event-id>",
		Short:       "Get full details for a single Meetup event by numeric ID",
		Example:     "  meetup-pp-cli events get 317929582 --json",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "events get", map[string]any{
					"endpoint": meetup.DefaultEndpoint,
					"event_id": args[0],
				})
			}
			c := newMeetupClient(flags)
			ev, err := c.GetEvent(cmd.Context(), args[0])
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), ev, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Title:   %s\n", ev.Title)
			fmt.Fprintf(out, "ID:      %s\n", ev.ID)
			fmt.Fprintf(out, "When:    %s -> %s\n", ev.DateTime, ev.EndTime)
			fmt.Fprintf(out, "Type:    %s (%s)\n", ev.EventType, ev.Status)
			if ev.Group != nil {
				fmt.Fprintf(out, "Group:   %s (%s)\n", ev.Group.Name, ev.Group.URLName)
			}
			if vs := ev.VenueSummary(); vs != "" {
				fmt.Fprintf(out, "Venue:   %s\n", vs)
			}
			if ev.FeeSettings != nil && ev.FeeSettings.Amount > 0 {
				fmt.Fprintf(out, "Fee:     %.2f %s\n", ev.FeeSettings.Amount, ev.FeeSettings.Currency)
			}
			fmt.Fprintf(out, "URL:     %s\n", ev.EventURL)
			if ev.Description != "" {
				fmt.Fprintf(out, "\n%s\n", ev.Description)
			}
			return nil
		},
	}

	eventsCmd.AddCommand(searchCmd, getCmd)
	return eventsCmd
}

func newMeetupGroupsCmd(flags *rootFlags) *cobra.Command {
	groupsCmd := &cobra.Command{
		Use:   "groups",
		Short: "Search Meetup groups and list group events",
	}

	var (
		query  string
		city   string
		lat    float64
		lon    float64
		radius int
		limit  int
	)

	searchCmd := &cobra.Command{
		Use:         "search",
		Short:       "Search public Meetup groups by keyword and location",
		Example:     "  meetup-pp-cli groups search --query startup --city Chennai --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if strings.TrimSpace(query) == "" {
				return fmt.Errorf("--query is required (e.g. --query startup)")
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "groups search", map[string]any{
					"endpoint": meetup.DefaultEndpoint,
					"query":    query,
					"city":     city,
					"lat":      lat,
					"lon":      lon,
				})
			}
			c := newMeetupClient(flags)
			groups, geo, err := c.SearchGroups(cmd.Context(), meetup.SearchGroupsParams{
				Query:  query,
				City:   city,
				Lat:    lat,
				Lon:    lon,
				Radius: radius,
				Limit:  limit,
			})
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), map[string]any{
					"query":  query,
					"center": geo,
					"count":  len(groups),
					"groups": groups,
				}, flags)
			}
			printGroupsTable(cmd.OutOrStdout(), groups)
			return nil
		},
	}
	searchCmd.Flags().StringVar(&query, "query", "", "Search keyword (required)")
	searchCmd.Flags().StringVar(&city, "city", "", "City name to search near")
	searchCmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees")
	searchCmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees")
	searchCmd.Flags().IntVar(&radius, "radius", 25, "Search radius in miles")
	searchCmd.Flags().IntVar(&limit, "limit", 20, "Maximum number of groups (1-50)")

	getCmd := &cobra.Command{
		Use:         "get <urlname>",
		Short:       "Get a Meetup group's profile by urlname",
		Example:     "  meetup-pp-cli groups get makers-tribe --json",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "groups get", map[string]any{
					"endpoint": meetup.DefaultEndpoint,
					"urlname":  args[0],
				})
			}
			c := newMeetupClient(flags)
			g, _, err := c.GetGroupWithEvents(cmd.Context(), args[0], false, 1)
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), g, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Name:     %s\n", g.Name)
			fmt.Fprintf(out, "URLName:  %s\n", g.URLName)
			fmt.Fprintf(out, "City:     %s, %s\n", g.City, g.Country)
			fmt.Fprintf(out, "URL:      %s\n", g.URL)
			if g.Description != "" {
				fmt.Fprintf(out, "\n%s\n", g.Description)
			}
			return nil
		},
	}

	var (
		past     bool
		inPerson bool
		evLimit  int
	)
	eventsCmd := &cobra.Command{
		Use:         "events <urlname>",
		Short:       "List upcoming or past events for a Meetup group",
		Example:     "  meetup-pp-cli groups events makers-tribe --in-person --json",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "groups events", map[string]any{
					"endpoint":  meetup.DefaultEndpoint,
					"urlname":   args[0],
					"past":      past,
					"in_person": inPerson,
				})
			}
			c := newMeetupClient(flags)
			g, events, err := c.GetGroupWithEvents(cmd.Context(), args[0], past, evLimit)
			if err != nil {
				return err
			}
			if inPerson {
				filtered := make([]meetup.Event, 0, len(events))
				for _, e := range events {
					if !meetup.IsLikelyOnline(e) {
						filtered = append(filtered, e)
					}
				}
				events = filtered
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), map[string]any{
					"group":  g,
					"count":  len(events),
					"events": events,
				}, flags)
			}
			printEventsTable(cmd.OutOrStdout(), events)
			return nil
		},
	}
	eventsCmd.Flags().BoolVar(&past, "past", false, "List past events instead of upcoming")
	eventsCmd.Flags().BoolVar(&inPerson, "in-person", false, "Only return in-person events")
	eventsCmd.Flags().IntVar(&evLimit, "limit", 20, "Maximum number of events")

	groupsCmd.AddCommand(searchCmd, getCmd, eventsCmd)
	return groupsCmd
}

func fetchAgendaEvents(
	ctx context.Context,
	c *meetup.Client,
	city string,
	lat, lon float64,
	radius int,
	queries, groups, excludes, categories []string,
	inPerson, strict bool,
	days, limitPerQuery int,
) ([]meetup.Event, error) {
	seen := map[string]meetup.Event{}
	now := time.Now()
	startRange := ""
	endRange := ""
	if days > 0 {
		startRange = now.Format(time.RFC3339)
		endRange = now.AddDate(0, 0, days).Format(time.RFC3339)
	}
	eventType := ""
	if inPerson {
		eventType = "PHYSICAL"
	}

	for _, q := range queries {
		evs, _, err := c.SearchEvents(ctx, meetup.SearchEventsParams{
			Query:          q,
			City:           city,
			Lat:            lat,
			Lon:            lon,
			Radius:         radius,
			EventType:      eventType,
			StartDateRange: startRange,
			EndDateRange:   endRange,
			Limit:          limitPerQuery,
		})
		if err != nil {
			return nil, fmt.Errorf("search %q: %w", q, err)
		}
		for _, e := range evs {
			if inPerson && meetup.IsLikelyOnline(e) {
				continue
			}
			if strict && !meetup.MatchesQueryStrict(e, q) {
				continue
			}
			if !meetup.MatchesCategories(e, categories) {
				continue
			}
			if meetup.MatchesExclude(e, excludes) {
				continue
			}
			if _, ok := seen[e.ID]; !ok {
				seen[e.ID] = e
			}
		}
	}

	for _, slug := range groups {
		_, evs, err := c.GetGroupWithEvents(ctx, slug, false, limitPerQuery)
		if err != nil {
			return nil, fmt.Errorf("group %q: %w", slug, err)
		}
		for _, e := range evs {
			if inPerson && meetup.IsLikelyOnline(e) {
				continue
			}
			if !meetup.MatchesCategories(e, categories) {
				continue
			}
			if days > 0 {
				if t, err := time.Parse(time.RFC3339, e.DateTime); err == nil {
					if t.Before(now) || t.After(now.AddDate(0, 0, days)) {
						continue
					}
				}
			}
			if meetup.MatchesExclude(e, excludes) {
				continue
			}
			if _, ok := seen[e.ID]; !ok {
				seen[e.ID] = e
			}
		}
	}

	out := make([]meetup.Event, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}
	meetup.SortEventsByTime(out)
	return out, nil
}

func newMeetupAgendaCmd(flags *rootFlags) *cobra.Command {
	var (
		city     string
		lat      float64
		lon      float64
		radius   int
		queries  string
		groups   string
		inPerson bool
		strict   bool
		category string
		days     int
		exclude  string
		limit    int
		save     bool
	)

	cmd := &cobra.Command{
		Use:         "agenda",
		Short:       "Build a deduplicated, chronological digest across multiple keywords and groups",
		Example:     "  meetup-pp-cli agenda --city Chennai --queries founders,business,marketing,ai --in-person --strict --days 21 --json",
		Annotations: map[string]string{"mcp:read-only-unless-flags": "save", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			if save && localDataDisabled() && !flags.dryRun {
				return fmt.Errorf("agenda --save is disabled while %s=1: it would save API data to the local store", noLocalDataEnvVar)
			}
			qList := parseCSVList(queries)
			gList := parseCSVList(groups)
			if len(qList) == 0 && len(gList) == 0 {
				return fmt.Errorf("provide --queries and/or --groups (e.g. --city Chennai --queries founders,marketing)")
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "agenda", map[string]any{
					"endpoint":  meetup.DefaultEndpoint,
					"city":      city,
					"queries":   qList,
					"groups":    gList,
					"in_person": inPerson,
					"strict":    strict,
					"category":  category,
					"days":      days,
					"save":      save,
				})
			}
			c := newMeetupClient(flags)
			events, err := fetchAgendaEvents(cmd.Context(), c, city, lat, lon, radius, qList, gList, parseCSVList(exclude), parseCSVList(category), inPerson, strict, days, limit)
			if err != nil {
				return err
			}

			var syncRes *meetup.SyncSummary
			if save {
				dbPath, err := meetup.DefaultDBPath()
				if err != nil {
					return err
				}
				st, err := meetup.OpenEventStore(dbPath)
				if err != nil {
					return err
				}
				defer st.Close()
				res, err := st.UpsertEvents(cmd.Context(), events, city, queries)
				if err != nil {
					return err
				}
				syncRes = &res
			}

			if flags.asJSON {
				payload := map[string]any{
					"city":    city,
					"queries": qList,
					"groups":  gList,
					"count":   len(events),
					"events":  events,
				}
				if syncRes != nil {
					payload["sync"] = syncRes
				}
				return writeMeetupJSON(cmd.OutOrStdout(), payload, flags)
			}
			printEventsTable(cmd.OutOrStdout(), events)
			return nil
		},
	}
	cmd.Flags().StringVar(&city, "city", "", "City name to search near")
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees")
	cmd.Flags().IntVar(&radius, "radius", 25, "Search radius in miles")
	cmd.Flags().StringVar(&queries, "queries", "", "Comma-separated keywords (e.g. founders,business,marketing,ai)")
	cmd.Flags().StringVar(&groups, "groups", "", "Comma-separated Meetup group urlnames (e.g. makers-tribe)")
	cmd.Flags().BoolVar(&inPerson, "in-person", false, "Only return in-person events (filters fake-physical online/Zoom events)")
	cmd.Flags().BoolVar(&strict, "strict", false, "Require each query keyword to appear in event title, description, or group")
	cmd.Flags().StringVar(&category, "category", "", "Comma-separated Meetup group topic categories to include (e.g. 'Career & Business,Technology')")
	cmd.Flags().IntVar(&days, "days", 21, "Lookahead window in days")
	cmd.Flags().StringVar(&exclude, "exclude", "", "Comma-separated keywords to exclude")
	cmd.Flags().IntVar(&limit, "limit", 20, "Max events per query/group")
	cmd.Flags().BoolVar(&save, "save", false, "Also save fetched events to local SQLite for drift tracking")
	return cmd
}

func newMeetupSyncCmd(flags *rootFlags) *cobra.Command {
	var (
		city     string
		lat      float64
		lon      float64
		radius   int
		queries  string
		groups   string
		inPerson bool
		strict   bool
		category string
		days     int
		exclude  string
		limit    int
	)

	cmd := &cobra.Command{
		Use:         "sync",
		Short:       "Sync upcoming Meetup events into local SQLite for offline search and drift tracking",
		Example:     "  meetup-pp-cli sync --city Chennai --queries founders,business,marketing,ai --in-person --strict --days 21 --json",
		Annotations: map[string]string{"pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "live"); err != nil {
				return err
			}
			qList := parseCSVList(queries)
			gList := parseCSVList(groups)
			if len(qList) == 0 && len(gList) == 0 {
				return fmt.Errorf("provide --queries and/or --groups to sync")
			}
			if flags.dryRun {
				dbPath, _ := meetup.DefaultDBPath()
				return emitDryRunPreview(cmd, flags, "sync", map[string]any{
					"endpoint":  meetup.DefaultEndpoint,
					"db_path":   dbPath,
					"city":      city,
					"queries":   qList,
					"groups":    gList,
					"in_person": inPerson,
					"strict":    strict,
					"category":  category,
					"days":      days,
				})
			}
			c := newMeetupClient(flags)
			events, err := fetchAgendaEvents(cmd.Context(), c, city, lat, lon, radius, qList, gList, parseCSVList(exclude), parseCSVList(category), inPerson, strict, days, limit)
			if err != nil {
				return err
			}
			dbPath, err := meetup.DefaultDBPath()
			if err != nil {
				return err
			}
			st, err := meetup.OpenEventStore(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			summary, err := st.UpsertEvents(cmd.Context(), events, city, queries)
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), summary, flags)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Synced %d events (%d new, %d rescheduled) -> %s\n",
				summary.TotalFetched, summary.NewCount, summary.RescheduledCount, summary.DBPath)
			return nil
		},
	}
	cmd.Flags().StringVar(&city, "city", "", "City name to search near")
	cmd.Flags().Float64Var(&lat, "lat", 0, "Latitude in decimal degrees")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Longitude in decimal degrees")
	cmd.Flags().IntVar(&radius, "radius", 25, "Search radius in miles")
	cmd.Flags().StringVar(&queries, "queries", "", "Comma-separated keywords")
	cmd.Flags().StringVar(&groups, "groups", "", "Comma-separated group urlnames")
	cmd.Flags().BoolVar(&inPerson, "in-person", false, "Only sync in-person events")
	cmd.Flags().BoolVar(&strict, "strict", false, "Require each query keyword to appear in event title, description, or group")
	cmd.Flags().StringVar(&category, "category", "", "Comma-separated Meetup group topic categories to include")
	cmd.Flags().IntVar(&days, "days", 21, "Lookahead window in days")
	cmd.Flags().StringVar(&exclude, "exclude", "", "Comma-separated keywords to exclude")
	cmd.Flags().IntVar(&limit, "limit", 20, "Max events per query/group")
	return cmd
}

func newMeetupWatchCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "watch",
		Short:       "Show newly added and rescheduled events since the previous local sync",
		Example:     "  meetup-pp-cli watch --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "local"); err != nil {
				return err
			}
			dbPath, err := meetup.DefaultDBPath()
			if err != nil {
				return err
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "watch", map[string]any{"db_path": dbPath})
			}
			st, err := meetup.OpenEventStoreReadOnly(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			report, err := st.Watch(cmd.Context())
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), report, flags)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Last sync: %s (tracked: %d)\n", report.LastSyncAt, report.TotalTracked)
			fmt.Fprintf(out, "\nNew events (%d):\n", len(report.NewEvents))
			newEvs := make([]meetup.Event, 0, len(report.NewEvents))
			for _, se := range report.NewEvents {
				newEvs = append(newEvs, se.Event)
			}
			printEventsTable(out, newEvs)
			if len(report.Rescheduled) > 0 {
				fmt.Fprintf(out, "\nRescheduled events (%d):\n", len(report.Rescheduled))
				for _, se := range report.Rescheduled {
					fmt.Fprintf(out, "- %s: %s -> %s (%s)\n", se.Title, se.PrevDateTime, se.DateTime, se.EventURL)
				}
			}
			return nil
		},
	}
}

func newMeetupLocalCmd(flags *rootFlags) *cobra.Command {
	var (
		query    string
		inPerson bool
	)
	cmd := &cobra.Command{
		Use:         "local",
		Short:       "Query locally synced Meetup events offline from SQLite",
		Example:     "  meetup-pp-cli local --query founders --in-person --json",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "local"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateDataSourceStrategy(flags, "local"); err != nil {
				return err
			}
			dbPath, err := meetup.DefaultDBPath()
			if err != nil {
				return err
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "local", map[string]any{
					"db_path":   dbPath,
					"query":     query,
					"in_person": inPerson,
				})
			}
			st, err := meetup.OpenEventStoreReadOnly(dbPath)
			if err != nil {
				return err
			}
			defer st.Close()
			rows, err := st.QueryLocalEvents(cmd.Context(), query, inPerson)
			if err != nil {
				return err
			}
			if flags.asJSON {
				return writeMeetupJSON(cmd.OutOrStdout(), map[string]any{
					"count":  len(rows),
					"events": rows,
				}, flags)
			}
			evs := make([]meetup.Event, 0, len(rows))
			for _, r := range rows {
				evs = append(evs, r.Event)
			}
			printEventsTable(cmd.OutOrStdout(), evs)
			return nil
		},
	}
	cmd.Flags().StringVar(&query, "query", "", "Substring filter across title, description, group, and venue")
	cmd.Flags().BoolVar(&inPerson, "in-person", false, "Only return in-person events")
	return cmd
}

func newMeetupICSCmd(flags *rootFlags) *cobra.Command {
	var (
		localOnly bool
		query     string
		city      string
		queries   string
		inPerson  bool
		days      int
		outFile   string
	)
	cmd := &cobra.Command{
		Use:         "ics",
		Short:       "Export Meetup events (live or locally synced) to iCalendar (.ics) format",
		Example:     "  meetup-pp-cli ics --local --in-person --out chennai-meetups.ics",
		Annotations: map[string]string{"mcp:read-only-unless-flags": "out", "pp:no-store-write": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			dsExplicit := cmd.Flags().Changed("data-source") || strings.TrimSpace(os.Getenv(dataSourceEnvVar)) != ""
			useLocal := localOnly || flags.dataSource == "local"
			if localOnly && dsExplicit && flags.dataSource == "live" {
				return unsupportedDataSourceError("local", flags.dataSource)
			}
			if !localOnly && cmd.Flags().Changed("city") && flags.dataSource == "local" {
				return unsupportedDataSourceError("live", flags.dataSource)
			}
			if flags.dryRun {
				return emitDryRunPreview(cmd, flags, "ics", map[string]any{
					"local":     useLocal,
					"city":      city,
					"queries":   queries,
					"query":     query,
					"in_person": inPerson,
					"out":       outFile,
				})
			}
			var events []meetup.Event
			if useLocal {
				dbPath, err := meetup.DefaultDBPath()
				if err != nil {
					return err
				}
				st, err := meetup.OpenEventStoreReadOnly(dbPath)
				if err != nil {
					return err
				}
				defer st.Close()
				localKeywords := parseCSVList(queries)
				if strings.TrimSpace(query) != "" {
					localKeywords = append(localKeywords, strings.TrimSpace(query))
				}
				rows, err := st.QueryLocalEventsMulti(cmd.Context(), localKeywords, inPerson)
				if err != nil {
					return err
				}
				for _, r := range rows {
					events = append(events, r.Event)
				}
			} else {
				qList := parseCSVList(queries)
				if len(qList) == 0 && query != "" {
					qList = []string{query}
				}
				if len(qList) == 0 {
					return fmt.Errorf("pass --local or --city + --queries")
				}
				c := newMeetupClient(flags)
				var err error
				events, err = fetchAgendaEvents(cmd.Context(), c, city, 0, 0, 25, qList, nil, nil, nil, inPerson, false, days, 20)
				if err != nil {
					return err
				}
			}

			ics := meetup.FormatICS(events, "Meetup Events")
			if outFile != "" {
				if err := os.WriteFile(outFile, []byte(ics), 0o644); err != nil {
					return err
				}
				fmt.Fprintf(cmd.OutOrStdout(), "Wrote %d events to %s\n", len(events), outFile)
				return nil
			}
			_, err := io.WriteString(cmd.OutOrStdout(), ics)
			return err
		},
	}
	cmd.Flags().BoolVar(&localOnly, "local", false, "Export from locally synced SQLite store instead of live API")
	cmd.Flags().StringVar(&query, "query", "", "Filter keyword (for --local) or single live query")
	cmd.Flags().StringVar(&city, "city", "", "City name for live export")
	cmd.Flags().StringVar(&queries, "queries", "", "Comma-separated keywords for live export")
	cmd.Flags().BoolVar(&inPerson, "in-person", false, "Only include in-person events")
	cmd.Flags().IntVar(&days, "days", 21, "Lookahead window in days for live export")
	cmd.Flags().StringVar(&outFile, "out", "", "Output .ics file path (defaults to stdout)")
	return cmd
}
