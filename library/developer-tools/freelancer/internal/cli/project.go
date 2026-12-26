// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written commands: fresh, find, project, bids. Preserved across reprints.

package cli

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/developer-tools/freelancer/internal/client"
)

func fetchProject(ctx context.Context, c *client.Client, id string) (*flProject, error) {
	raw, err := c.GetNoCache(ctx, replacePathParam(projectPath, "project_id", id), map[string]string{
		"full_description":      "true",
		"job_details":           "true",
		"upgrade_details":       "true",
		"owner_info":            "true",
		"qualification_details": "true",
	})
	if err != nil {
		return nil, err
	}
	var p flProject
	if err := decodeResult(raw, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

func validProjectID(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("missing required argument <project_id>")
	}
	if n, err := strconv.ParseInt(args[0], 10, 64); err != nil || n <= 0 {
		return fmt.Errorf("project id must be a positive number, got %q", args[0])
	}
	return nil
}

// pp:data-source live
func newNovelProjectCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "project <project_id>",
		Short: "One posting in full: description, budget, bids, employer and who may bid",
		Long: `Read one project with its full description, budget, bid count and average,
the employer's country, reviews and payment verification, and the bidding
restrictions the API reports (Preferred Freelancers only, qualification, sealed,
NDA). For the raw API object use: projects get <project_id>.`,
		Example:     "  freelancer-pp-cli project 40883553 --json",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"pp:data-source": "live", "pp:method": "GET", "pp:path": projectPath, "pp:happy-args": "project_id=40883604", "mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flags.dryRun {
				return writeDryRun(cmd.OutOrStdout(), flags, "GET "+projectPath)
			}
			if err := validProjectID(args); err != nil {
				return usageErr(err)
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			p, err := fetchProject(cmd.Context(), c, args[0])
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			v := viewOf(*p, time.Now(), true)
			out := struct {
				postingView
				Status        string `json:"status"`
				BidPeriodDays int    `json:"bid_period_days"`
				EmployerCity  string `json:"employer_city"`
				HireMe        bool   `json:"hire_me"`
			}{postingView: v, Status: p.FrontendStatus, BidPeriodDays: p.BidPeriod, HireMe: p.HireMe}
			if out.Status == "" {
				out.Status = p.Status
			}
			if p.OwnerInfo != nil {
				out.EmployerCity = p.OwnerInfo.City
			}
			return emitJSON(cmd, flags, out)
		},
	}
	return cmd
}
