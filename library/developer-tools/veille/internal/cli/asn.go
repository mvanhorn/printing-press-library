// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source local

package cli

import (
	"context"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/veille/internal/store"
)

type asnGroup struct {
	ASN        string   `json:"asn"`
	Org        string   `json:"org,omitempty"`
	Type       string   `json:"type,omitempty"`
	IPs        int      `json:"ips"`
	AvgThreat  float64  `json:"avg_threat"`
	MaxThreat  int      `json:"max_threat"`
	VPN        int      `json:"vpn"`
	Proxy      int      `json:"proxy"`
	Tor        int      `json:"tor"`
	Datacenter int      `json:"datacenter"`
	Abuser     int      `json:"abuser"`
	Countries  []string `json:"countries"`
	threatSum  int
	threatN    int
}

type asnView struct {
	Since     string     `json:"since"`
	IPs       int        `json:"ips"`
	ASNs      int        `json:"asns"`
	Unchecked []string   `json:"unchecked,omitempty"`
	Groups    []asnGroup `json:"groups"`
	Note      string     `json:"note,omitempty"`
}

// ipAnswer is the part of a stored IP answer the roll-up reads.
type ipAnswer struct {
	IP      string
	ASN     string
	Org     string
	Type    string
	Country string
	Threat  int
	Flags   map[string]bool
}

// latestIPAnswers returns the newest stored IP answer per address since a
// timestamp.
func latestIPAnswers(ctx context.Context, db *store.Store, since string) ([]ipAnswer, error) {
	out := make([]ipAnswer, 0)
	if db == nil {
		return out, nil
	}
	rows, err := db.DB().QueryContext(ctx, `SELECT `+checkColumns+` FROM vl_checks c
		WHERE kind = 'ip' AND at >= ? AND id = (SELECT id FROM vl_checks d WHERE d.kind = 'ip' AND d.input = c.input
			ORDER BY at DESC, id DESC LIMIT 1)`, since)
	if err != nil {
		return nil, fmt.Errorf("reading local history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		c, err := scanCheck(rows)
		if err != nil {
			return nil, err
		}
		m, err := decodeObject(c.Body)
		if err != nil {
			continue
		}
		out = append(out, ipAnswerFrom(c.Input, m))
	}
	return out, rows.Err()
}

func ipAnswerFrom(ip string, m map[string]any) ipAnswer {
	a := ipAnswer{IP: ip, ASN: stringAt(m, "asn.asn"), Org: stringAt(m, "asn/org"), Type: stringAt(m, "asn.type"),
		Country: strings.ToUpper(stringAt(m, "location.country_code")), Threat: -1, Flags: map[string]bool{}}
	if v, ok := intAt(m, "threat_score"); ok {
		a.Threat = v
	}
	for _, f := range []string{"is_vpn", "is_proxy", "is_tor", "is_datacenter", "is_abuser"} {
		a.Flags[f] = isTrue(m, f)
	}
	if a.ASN == "" || a.ASN == "0" {
		a.ASN = "unknown"
	}
	return a
}

// rollUpASNs groups IP answers by ASN, most IPs first.
func rollUpASNs(answers []ipAnswer) []asnGroup {
	byASN := map[string]*asnGroup{}
	countries := map[string]map[string]bool{}
	for _, a := range answers {
		g, ok := byASN[a.ASN]
		if !ok {
			g = &asnGroup{ASN: a.ASN, Org: a.Org, Type: a.Type, MaxThreat: -1}
			byASN[a.ASN] = g
			countries[a.ASN] = map[string]bool{}
		}
		g.IPs++
		if a.Threat >= 0 {
			g.threatSum += a.Threat
			g.threatN++
			if a.Threat > g.MaxThreat {
				g.MaxThreat = a.Threat
			}
		}
		g.VPN += boolInt(a.Flags["is_vpn"])
		g.Proxy += boolInt(a.Flags["is_proxy"])
		g.Tor += boolInt(a.Flags["is_tor"])
		g.Datacenter += boolInt(a.Flags["is_datacenter"])
		g.Abuser += boolInt(a.Flags["is_abuser"])
		if a.Country != "" {
			countries[a.ASN][a.Country] = true
		}
	}
	out := make([]asnGroup, 0, len(byASN))
	for k, g := range byASN {
		if g.threatN > 0 {
			g.AvgThreat = math.Round(float64(g.threatSum)/float64(g.threatN)*10) / 10
		}
		if g.MaxThreat < 0 {
			g.MaxThreat = 0
		}
		g.Countries = sortedKeys(countries[k])
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IPs != out[j].IPs {
			return out[i].IPs > out[j].IPs
		}
		if out[i].AvgThreat != out[j].AvgThreat {
			return out[i].AvgThreat > out[j].AvgThreat
		}
		return out[i].ASN < out[j].ASN
	})
	return out
}

var asnPattern = regexp.MustCompile(`^(?i:AS)?[0-9]{1,10}$`)

func newNovelAsnCmd(flags *rootFlags) *cobra.Command {
	var flagSince, flagEmit, flagColumn string
	var flagFrom []string
	var flagMinThreat int

	cmd := &cobra.Command{
		Use:   "asn",
		Short: "Roll IPs already checked up by network (ASN): IP count, threat, VPN/proxy/Tor/datacenter share; or emit a blocklist",
		Long: `Use this command to roll up IPs already checked into an ASN report or a
blocklist. Do NOT use this command to check new IPs (it never calls the
API); use 'batch' with kind ip first.

asn reads the newest stored answer of every IP checked since --since (by
any command: intelligence ip, batch ip, signup) and groups them by
autonomous system: organization, network type, IP count, average and
maximum threat score, how many are VPN, proxy, Tor, datacenter or known
abusers, and the countries seen. --from limits the report to the IPs in a
file (a plain list or a CSV column) and lists those never checked.
--emit ips prints one IP per line whose threat score is at least
--min-threat; --emit asns prints the ASNs whose average threat is at least
--min-threat (firewall or WAF blocklist input). An empty history reports
zero networks.`,
		Example: strings.Trim(`
  veille-pp-cli asn --since 7d --json
  veille-pp-cli asn --from signups-ips.txt --since 30d
  veille-pp-cli asn --since 7d --emit ips --min-threat 75 > blocklist.txt`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "local",
			"pp:happy-args":  "--since=7d",
			"mcp:read-flags": "from",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "asn")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("asn takes no arguments; use --from to limit it to a list of IPs"))
			}
			emit := strings.ToLower(strings.TrimSpace(flagEmit))
			if emit != "" && emit != "ips" && emit != "asns" {
				return usageErr(fmt.Errorf("--emit must be ips or asns"))
			}
			since, err := parseSinceFlag("since", firstNonEmpty(flagSince, "30d"))
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			answers, err := latestIPAnswers(ctx, vlStoreIfPresent(ctx), since)
			if err != nil {
				return err
			}
			view := asnView{Since: firstNonEmpty(flagSince, "30d")}
			if len(flagFrom) > 0 {
				values, _, err := readValues(cmd, flagFrom, nil, flagColumn, "ip")
				if err != nil {
					return err
				}
				want := map[string]bool{}
				for _, v := range values {
					want[normalizeInput("ip", v.Value)] = true
				}
				kept := make([]ipAnswer, 0, len(answers))
				have := map[string]bool{}
				for _, a := range answers {
					if want[a.IP] {
						kept = append(kept, a)
						have[a.IP] = true
					}
				}
				answers = kept
				view.Unchecked = make([]string, 0)
				for _, ip := range sortedKeys(want) {
					if !have[ip] {
						view.Unchecked = append(view.Unchecked, ip)
					}
				}
			}
			view.Groups = rollUpASNs(answers)
			view.IPs, view.ASNs = len(answers), len(view.Groups)
			if view.IPs == 0 {
				view.Note = "no IP answers in the local history for this window; check IPs first with 'batch ip' or 'intelligence ip'"
			}
			if emit != "" {
				list := make([]string, 0)
				if emit == "ips" {
					for _, a := range answers {
						// Only well-formed addresses reach a blocklist.
						if a.Threat >= flagMinThreat && net.ParseIP(a.IP) != nil {
							list = append(list, a.IP)
						}
					}
					sort.Strings(list)
				} else {
					for _, g := range view.Groups {
						if g.AvgThreat >= float64(flagMinThreat) && asnPattern.MatchString(g.ASN) {
							list = append(list, g.ASN)
						}
					}
				}
				if flags.asJSON || flags.agent || flags.selectFields != "" {
					return printJSONFiltered(cmd.OutOrStdout(), map[string]any{"emit": emit, "min_threat": flagMinThreat, "count": len(list), "items": list}, flags)
				}
				for _, item := range list {
					fmt.Fprintln(cmd.OutOrStdout(), item)
				}
				return nil
			}
			rows := make([]map[string]any, 0, len(view.Groups))
			for _, g := range view.Groups {
				rows = append(rows, map[string]any{"asn": g.ASN, "org": g.Org, "type": g.Type, "ips": g.IPs, "avg_threat": g.AvgThreat,
					"max_threat": g.MaxThreat, "vpn": g.VPN, "proxy": g.Proxy, "tor": g.Tor, "datacenter": g.Datacenter,
					"abuser": g.Abuser, "countries": strings.Join(g.Countries, " ")})
			}
			if len(view.Unchecked) > 0 && wantsHumanTable(cmd.OutOrStdout(), flags) {
				fmt.Fprintf(cmd.ErrOrStderr(), "%d IPs from --from were never checked; run: veille-pp-cli batch ip --file <file>\n", len(view.Unchecked))
			}
			return emitResult(cmd, flags, view, rows, []string{"asn", "org", "type", "ips", "avg_threat", "max_threat", "vpn", "proxy", "tor", "datacenter", "abuser", "countries"}, view.Note)
		},
	}
	cmd.Flags().StringVar(&flagSince, "since", "30d", "Use IP answers stored since this (7d, 12h, 2w or a date)")
	cmd.Flags().StringArrayVar(&flagFrom, "from", nil, "Limit the report to the IPs in this file (plain list or CSV; repeatable; - for stdin)")
	cmd.Flags().StringVar(&flagColumn, "column", "", "CSV column of --from holding the IPs (default: an ip-like header)")
	cmd.Flags().StringVar(&flagEmit, "emit", "", "Print a list instead of the report: ips (threat >= --min-threat) or asns (average threat >= --min-threat)")
	cmd.Flags().IntVar(&flagMinThreat, "min-threat", maliciousScore, "Threat score cut-off for --emit")
	return cmd
}
