// Copyright 2026 praburajasekaran and contributors. Licensed under Apache-2.0. See LICENSE.

package meetup

import (
	"fmt"
	"strings"
	"time"
)

// FormatICS renders a list of Meetup events as a valid RFC 5545 iCalendar (.ics) document.
func FormatICS(events []Event, calName string) string {
	if calName == "" {
		calName = "Meetup Events"
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\n")
	b.WriteString("VERSION:2.0\r\n")
	b.WriteString("PRODID:-//meetup-pp-cli//Printing Press//EN\r\n")
	b.WriteString("CALSCALE:GREGORIAN\r\n")
	b.WriteString("X-WR-CALNAME:" + escapeICS(calName) + "\r\n")

	nowUTC := time.Now().UTC().Format("20060102T150405Z")
	for _, e := range events {
		start, err := time.Parse(time.RFC3339, e.DateTime)
		if err != nil {
			continue
		}
		end := start.Add(2 * time.Hour)
		if e.EndTime != "" {
			if parsedEnd, err := time.Parse(time.RFC3339, e.EndTime); err == nil {
				end = parsedEnd
			}
		}
		b.WriteString("BEGIN:VEVENT\r\n")
		b.WriteString(fmt.Sprintf("UID:meetup-%s@meetup-pp-cli\r\n", e.ID))
		b.WriteString("DTSTAMP:" + nowUTC + "\r\n")
		b.WriteString("DTSTART:" + start.UTC().Format("20060102T150405Z") + "\r\n")
		b.WriteString("DTEND:" + end.UTC().Format("20060102T150405Z") + "\r\n")
		b.WriteString("SUMMARY:" + escapeICS(e.Title) + "\r\n")
		if loc := e.VenueSummary(); loc != "" {
			b.WriteString("LOCATION:" + escapeICS(loc) + "\r\n")
		}
		if e.EventURL != "" {
			b.WriteString("URL:" + e.EventURL + "\r\n")
		}
		descParts := []string{}
		if e.Group != nil && e.Group.Name != "" {
			descParts = append(descParts, "Group: "+e.Group.Name)
		}
		if e.EventURL != "" {
			descParts = append(descParts, "Link: "+e.EventURL)
		}
		if e.Description != "" {
			d := e.Description
			if runes := []rune(d); len(runes) > 400 {
				d = string(runes[:400]) + "..."
			}
			descParts = append(descParts, d)
		}
		if len(descParts) > 0 {
			b.WriteString("DESCRIPTION:" + escapeICS(strings.Join(descParts, "\n")) + "\r\n")
		}
		b.WriteString("END:VEVENT\r\n")
	}

	b.WriteString("END:VCALENDAR\r\n")
	return b.String()
}

func escapeICS(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, ";", "\\;")
	s = strings.ReplaceAll(s, ",", "\\,")
	s = strings.ReplaceAll(s, "\r\n", "\\n")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}
