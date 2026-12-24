// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"math"
	"strings"

	"github.com/spf13/cobra"
)

type crosscheckResult struct {
	Query       string    `json:"query"`
	Status      string    `json:"status"`
	DistanceM   *float64  `json:"distance_m"`
	MaxM        float64   `json:"max_m"`
	StoredLat   float64   `json:"stored_lat"`
	StoredLon   float64   `json:"stored_lon"`
	Match       *banMatch `json:"match"`
	Explanation string    `json:"explanation"`
}

func newNovelCrosscheckCmd(flags *rootFlags) *cobra.Command {
	var lat, lon, maxM float64
	var postcode, citycode string
	var strict bool

	cmd := &cobra.Command{
		Use:   "crosscheck [address]",
		Short: "Check whether a stored coordinate really sits at its address, with the distance in meters.",
		Long: strings.Trim(`
Geocode a French address with the Base Adresse Nationale and measure the
straight-line distance to a coordinate you already hold (from a CRM, a GPS
fix, a field survey). Status is ok when the distance is within --max-m,
mismatch when it is farther, and not_found when BAN has no match. Exits 0 for
every status; add --strict to exit 1 on mismatch or not_found.`, "\n"),
		Example: strings.Trim(`
  ban-adresse-pp-cli crosscheck "20 avenue de Segur 75007 Paris" --lat 48.8507 --lon 2.3086 --max-m 100
  ban-adresse-pp-cli crosscheck "8 bd du port Pornichet" --lat 47.2588 --lon -2.3410 --agent`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "address=20 avenue de Segur 75007 Paris;--lat=48.8507;--lon=2.3086;--max-m=100",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := requireFiniteFlags(map[string]float64{"lat": lat, "lon": lon, "max-m": maxM}); err != nil {
				return err
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "crosscheck")
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			if q == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("an address argument is required"))
			}
			if !cmd.Flags().Changed("lat") || !cmd.Flags().Changed("lon") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("--lat and --lon (WGS84 decimal degrees) are required"))
			}
			if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
				return usageErr(fmt.Errorf("--lat must be in [-90,90] and --lon in [-180,180]"))
			}
			if maxM <= 0 {
				return usageErr(fmt.Errorf("--max-m must be positive"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			features, err := banSearch(cmd.Context(), c, q, 1, map[string]string{"postcode": postcode, "citycode": citycode})
			if err != nil {
				return classifyAPIErrorOnly(err)
			}
			res := crosscheckResult{Query: q, MaxM: maxM, StoredLat: lat, StoredLon: lon}
			if len(features) == 0 {
				res.Status = "not_found"
				res.Explanation = "BAN returned no match for this address"
			} else {
				m := features[0].match()
				res.Match = &m
				d := math.Round(haversineMeters(lat, lon, m.Lat, m.Lon)*10) / 10
				res.DistanceM = &d
				if d <= maxM {
					res.Status = "ok"
					res.Explanation = fmt.Sprintf("stored point is %.1f m from %s", d, m.Label)
				} else {
					res.Status = "mismatch"
					res.Explanation = fmt.Sprintf("stored point is %.1f m from %s, beyond --max-m %.0f", d, m.Label, maxM)
				}
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				if err := printJSONFiltered(cmd.OutOrStdout(), res, flags); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", res.Status, res.Explanation)
			}
			if strict && res.Status != "ok" {
				return &cliError{code: 1, err: fmt.Errorf("crosscheck %s", res.Status)}
			}
			return nil
		},
	}
	cmd.Flags().Float64Var(&lat, "lat", 0, "Stored latitude to check (WGS84)")
	cmd.Flags().Float64Var(&lon, "lon", 0, "Stored longitude to check (WGS84)")
	cmd.Flags().Float64Var(&maxM, "max-m", 50, "Maximum acceptable distance in meters")
	cmd.Flags().StringVar(&postcode, "postcode", "", "Restrict the geocode to a postal code")
	cmd.Flags().StringVar(&citycode, "citycode", "", "Restrict the geocode to an INSEE commune code")
	cmd.Flags().BoolVar(&strict, "strict", false, "Exit 1 when the status is not ok")
	return cmd
}
