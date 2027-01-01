// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/travel/digitraffic-fi/internal/client"

	"github.com/spf13/cobra"
)

type aisVesselMeta struct {
	MMSI        int64   `json:"mmsi"`
	IMO         int64   `json:"imo"`
	Name        string  `json:"name"`
	CallSign    string  `json:"callSign"`
	Destination string  `json:"destination"`
	ETA         int64   `json:"eta"`
	Draught     float64 `json:"draught"`
	ShipType    int     `json:"shipType"`
	Timestamp   int64   `json:"timestamp"`
}

type portVisit struct {
	VisitID    string `json:"visitId"`
	VesselID   string `json:"vesselId"`
	VesselName string `json:"vesselName"`
	PortOfCall string `json:"portOfCall"`
	PortName   string `json:"portName,omitempty"`
	Berth      string `json:"berth,omitempty"`
	ETA        string `json:"eta"`
	ETD        string `json:"etd"`
	ATA        string `json:"ata"`
	ATD        string `json:"atd"`
	Status     string `json:"status"`
	UpdateTime string `json:"updateTime"`
}

type vesselPosition struct {
	Lat        float64  `json:"lat"`
	Lon        float64  `json:"lon"`
	SpeedKn    *float64 `json:"speed_kn"`
	CourseDeg  *float64 `json:"course_deg"`
	HeadingDeg *int     `json:"heading_deg"`
	NavStatus  string   `json:"nav_status"`
	Timestamp  string   `json:"timestamp"`
	AgeMinutes int      `json:"age_minutes"`
}

type vesselView struct {
	MMSI          int64           `json:"mmsi"`
	IMO           int64           `json:"imo,omitempty"`
	Name          string          `json:"name"`
	CallSign      string          `json:"call_sign,omitempty"`
	ShipType      string          `json:"ship_type"`
	Destination   string          `json:"destination,omitempty"`
	ETA           string          `json:"eta,omitempty"`
	DraughtM      float64         `json:"draught_m,omitempty"`
	Position      *vesselPosition `json:"position"`
	PortCalls     []portVisit     `json:"port_calls"`
	OtherMatches  []string        `json:"other_matches,omitempty"`
	FetchFailures []fetchFailure  `json:"fetch_failures,omitempty"`
}

var mmsiRe = regexp.MustCompile(`^[0-9]{9}$`)
var imoRe = regexp.MustCompile(`^(?i:imo)?\s*([0-9]{7})$`)

func newNovelVesselCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "vessel [vessel]",
		Short: "Latest AIS position, speed, heading, destination and port calls for a ship by MMSI, IMO or name.",
		Long: `Look up one ship in Finnish waters by MMSI (9 digits), IMO (7 digits) or name:
latest AIS position and speed, destination and ETA, and its Finnish port-call visits.

Use this command to follow one ship.
Do NOT use it to see everything arriving at a port; use 'port' instead.`,
		Example: `  digitraffic-fi-pp-cli vessel 230629000
  digitraffic-fi-pp-cli vessel "viking grace" --agent`,
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "vessel=230629000"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "vessel")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("vessel MMSI, IMO or name is required"))
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()

			var meta aisVesselMeta
			view := vesselView{PortCalls: []portVisit{}}
			if mmsiRe.MatchString(q) {
				if err := dtGet(ctx, c, dtMarineBase+"/api/ais/v1/vessels/"+q, nil, &meta); err != nil {
					if isNotFound(err) {
						return notFoundErr(fmt.Errorf("no AIS metadata for MMSI %s: %w", q, err))
					}
					return classifyAPIErrorOnly(fmt.Errorf("fetching AIS metadata for MMSI %s: %w", q, err))
				}
			} else {
				var all []aisVesselMeta
				if err := dtGet(ctx, c, dtMarineBase+"/api/ais/v1/vessels", nil, &all); err != nil {
					return classifyAPIErrorOnly(fmt.Errorf("fetching AIS vessel list: %w", err))
				}
				matches := matchVessels(all, q)
				if len(matches) == 0 {
					return notFoundErr(fmt.Errorf("no vessel matches %q in Digitraffic AIS metadata", q))
				}
				meta = matches[0]
				for _, m := range boundedTake(matches[1:], 5) {
					view.OtherMatches = append(view.OtherMatches, fmt.Sprintf("%s (MMSI %d)", m.Name, m.MMSI))
				}
			}
			view.MMSI, view.IMO, view.Name, view.CallSign = meta.MMSI, meta.IMO, meta.Name, meta.CallSign
			view.ShipType = shipTypeName(meta.ShipType)
			view.Destination = strings.TrimSpace(meta.Destination)
			view.ETA = decodeAISETA(meta.ETA, time.Now().UTC())
			view.DraughtM = meta.Draught / 10

			var loc struct {
				Features []struct {
					Geometry struct {
						Coordinates []float64 `json:"coordinates"`
					} `json:"geometry"`
					Properties struct {
						Sog               float64 `json:"sog"`
						Cog               float64 `json:"cog"`
						NavStat           int     `json:"navStat"`
						Heading           int     `json:"heading"`
						TimestampExternal int64   `json:"timestampExternal"`
					} `json:"properties"`
				} `json:"features"`
			}
			if err := dtGetLive(ctx, c, dtMarineBase+"/api/ais/v1/locations", map[string]string{"mmsi": strconv.FormatInt(meta.MMSI, 10)}, &loc); err != nil {
				view.FetchFailures = append(view.FetchFailures, fetchFailure{Source: "ais locations", Error: err.Error()})
			} else if len(loc.Features) > 0 && len(loc.Features[0].Geometry.Coordinates) >= 2 && loc.Features[0].Properties.TimestampExternal > 0 {
				f := loc.Features[0]
				ts := time.UnixMilli(f.Properties.TimestampExternal).UTC()
				p := &vesselPosition{
					Lat: f.Geometry.Coordinates[1], Lon: f.Geometry.Coordinates[0],
					NavStatus: navStatusName(f.Properties.NavStat), Timestamp: ts.Format(time.RFC3339),
					AgeMinutes: int(time.Since(ts).Minutes()),
				}
				// AIS "not available" sentinels: sog 102.3, cog 360, heading 511.
				if f.Properties.Sog < 102.3 {
					p.SpeedKn = &f.Properties.Sog
				}
				if f.Properties.Cog < 360 {
					p.CourseDeg = &f.Properties.Cog
				}
				if f.Properties.Heading >= 0 && f.Properties.Heading < 360 {
					p.HeadingDeg = &f.Properties.Heading
				}
				view.Position = p
			}
			if meta.IMO > 0 {
				view.PortCalls = vesselPortCalls(ctx, c, meta.IMO, &view.FetchFailures)
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d lookups failed; see fetch_failures\n", len(view.FetchFailures))
			}
			return printJSONFilteredKeep(cmd.OutOrStdout(), view, flags, portVisitKeepFields...)
		},
	}
	return cmd
}

// matchVessels ranks AIS metadata by IMO, exact name, prefix, then substring.
func matchVessels(all []aisVesselMeta, q string) []aisVesselMeta {
	if m := imoRe.FindStringSubmatch(q); m != nil {
		imo, _ := strconv.ParseInt(m[1], 10, 64)
		var out []aisVesselMeta
		for _, v := range all {
			if v.IMO == imo {
				out = append(out, v)
			}
		}
		return out
	}
	lq := strings.ToLower(q)
	var exact, prefix, sub []aisVesselMeta
	for _, v := range all {
		n := strings.ToLower(strings.TrimSpace(v.Name))
		switch {
		case n == lq:
			exact = append(exact, v)
		case strings.HasPrefix(n, lq):
			prefix = append(prefix, v)
		case strings.Contains(n, lq):
			sub = append(sub, v)
		}
	}
	return append(append(exact, prefix...), sub...)
}

// decodeAISETA decodes the AIS packed ETA (month<<16 | day<<11 | hour<<6 |
// minute) into an RFC3339 UTC time in the current or next year. Returns ""
// when the value is "not available".
func decodeAISETA(eta int64, now time.Time) string {
	month := int((eta >> 16) & 0xF)
	day := int((eta >> 11) & 0x1F)
	hour := int((eta >> 6) & 0x1F)
	minute := int(eta & 0x3F)
	if month < 1 || month > 12 || day < 1 || hour > 23 || minute > 59 {
		return ""
	}
	t := time.Date(now.Year(), time.Month(month), day, hour, minute, 0, 0, time.UTC)
	if t.Day() != day {
		return "" // impossible date such as 31 November
	}
	if t.Before(now.AddDate(0, -6, 0)) {
		t = t.AddDate(1, 0, 0)
	}
	return t.Format(time.RFC3339)
}

func shipTypeName(code int) string {
	switch {
	case code == 30:
		return "fishing"
	case code == 31 || code == 32 || code == 52:
		return "tug/towing"
	case code == 35:
		return "military"
	case code == 36:
		return "sailing"
	case code == 37:
		return "pleasure craft"
	case code >= 40 && code <= 49:
		return "high-speed craft"
	case code == 50:
		return "pilot"
	case code == 51:
		return "search and rescue"
	case code >= 60 && code <= 69:
		return "passenger"
	case code >= 70 && code <= 79:
		return "cargo"
	case code >= 80 && code <= 89:
		return "tanker"
	case code == 0:
		return "unknown"
	}
	return "other (" + strconv.Itoa(code) + ")"
}

func navStatusName(n int) string {
	names := map[int]string{
		0: "under way using engine", 1: "at anchor", 2: "not under command", 3: "restricted manoeuvrability",
		4: "constrained by draught", 5: "moored", 6: "aground", 7: "engaged in fishing", 8: "under way sailing",
		14: "AIS-SART active", 15: "not defined",
	}
	if s, ok := names[n]; ok {
		return s
	}
	return "status " + strconv.Itoa(n)
}

// vesselPortCalls returns the vessel's port calls nearest to now (recent and
// upcoming). It reads the live v1 port-calls feed and falls back to v2 visits.
func vesselPortCalls(ctx context.Context, c *client.Client, imo int64, failures *[]fetchFailure) []portVisit {
	now := time.Now().UTC()
	imoS := strconv.FormatInt(imo, 10)
	calls, err := fetchPortCallsV1(ctx, c, map[string]string{"imo": imoS}, 30, 14)
	if err != nil {
		*failures = append(*failures, fetchFailure{Source: "port-call v1", Error: err.Error()})
		if err := dtGet(ctx, c, dtMarineBase+"/api/port-call/v2/visits", map[string]string{"imo": imoS}, &calls); err != nil {
			*failures = append(*failures, fetchFailure{Source: "port-call v2 visits", Error: err.Error()})
			return []portVisit{}
		}
	}
	// Keep calls from the last two days onward, soonest first; calls with
	// no timestamps go last.
	cutoff := now.AddDate(0, 0, -2)
	kept := make([]portVisit, 0, len(calls))
	for _, v := range calls {
		ref, ok := tsTime(firstNonEmpty(v.ATD, v.ETD, v.ATA, v.ETA))
		if !ok || !ref.Before(cutoff) {
			kept = append(kept, v)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		ti, oki := tsTime(firstNonEmpty(kept[i].ATA, kept[i].ETA))
		tj, okj := tsTime(firstNonEmpty(kept[j].ATA, kept[j].ETA))
		if oki != okj {
			return oki
		}
		return ti.Before(tj)
	})
	return boundedTake(kept, 10)
}
