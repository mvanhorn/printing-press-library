// Copyright 2026 Josselin and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live
// pp:client-call

package cli

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

// signupView is the one-verdict answer for a sign-up.
type signupView struct {
	Decision string       `json:"decision"` // allow, review or block
	Reasons  []string     `json:"reasons"`
	Credits  int          `json:"credits"`
	Email    *checkResult `json:"email,omitempty"`
	IP       *checkResult `json:"ip,omitempty"`
	Phone    *checkResult `json:"phone,omitempty"`
}

// signupThresholds are the score cut-offs of the decision.
type signupThresholds struct {
	BlockThreat  int
	ReviewThreat int
	ReviewRisk   int
}

// decideSignup turns up to three check results into allow, review or block
// with the reasons behind it. A failed check never allows silently: it
// sends the sign-up to review.
func decideSignup(email, ip, phone *checkResult, t signupThresholds) (string, []string) {
	block := make([]string, 0)
	review := make([]string, 0)
	failed := func(label string, r *checkResult) bool {
		if r == nil {
			return false
		}
		if r.Skipped != "" {
			block = append(block, fmt.Sprintf("%s: %s", label, r.Skipped))
			return true
		}
		if !r.OK {
			review = append(review, fmt.Sprintf("%s check failed: %s", label, firstNonEmpty(r.Error, "no answer")))
			return true
		}
		return false
	}
	if email != nil && !failed("email", email) {
		why := firstNonEmpty(strings.Join(email.Reasons, ", "), email.Verdict)
		switch email.Verdict {
		case "disposable", "invalid":
			block = append(block, "email: "+why)
		case "risky":
			// summarize marks an email risky at the default score of 50, so
			// apply --review-risk to the score separately from the other
			// warning signs (role account, relay domain, typo, API verdict).
			signs := make([]string, 0, len(email.Reasons))
			for _, r := range email.Reasons {
				if !strings.HasPrefix(r, "risk score ") {
					signs = append(signs, r)
				}
			}
			overScore := email.Score != nil && *email.Score >= t.ReviewRisk
			if overScore {
				signs = append(signs, fmt.Sprintf("risk score %d", *email.Score))
			}
			switch {
			case len(signs) > 0:
				review = append(review, "email: "+strings.Join(signs, ", "))
			case email.Kind == "emailq" || email.Score == nil:
				// The API itself qualified the mailbox as risky.
				review = append(review, "email: "+why)
			}
		case "unknown":
			review = append(review, "email: deliverability unknown")
		default:
			if email.Score != nil && *email.Score >= t.ReviewRisk {
				review = append(review, fmt.Sprintf("email: risk score %d", *email.Score))
			}
		}
	}
	if ip != nil && !failed("ip", ip) {
		m := ip.object()
		score := -1
		if ip.Score != nil {
			score = *ip.Score
		}
		switch {
		case isTrue(m, "is_tor"):
			block = append(block, "ip: Tor exit node")
		case isTrue(m, "is_abuser"):
			block = append(block, "ip: known abuser")
		case isTrue(m, "is_bogon"):
			block = append(block, "ip: bogon (unroutable) address")
		case score >= t.BlockThreat:
			block = append(block, fmt.Sprintf("ip: threat score %d", score))
		}
		for _, f := range []struct{ key, label string }{{"is_vpn", "VPN"}, {"is_proxy", "proxy"}, {"is_datacenter", "datacenter network"}, {"is_crawler", "crawler"}} {
			if isTrue(m, f.key) {
				review = append(review, "ip: "+f.label)
			}
		}
		if score >= t.ReviewThreat && score < t.BlockThreat {
			review = append(review, fmt.Sprintf("ip: threat score %d", score))
		}
	}
	if phone != nil && !failed("phone", phone) {
		m := phone.object()
		switch phone.Verdict {
		case "invalid":
			block = append(block, "phone: not a valid number")
		case "disposable":
			block = append(block, "phone: disposable number")
		}
		if isTrue(m, "is_spam") {
			review = append(review, "phone: reported as spam")
		}
		if isTrue(m, "is_virtual") {
			review = append(review, "phone: virtual (VoIP) number")
		}
		if isTrue(m, "is_threat") {
			review = append(review, "phone: flagged as a threat")
		}
		if phone.Score != nil && *phone.Score >= t.ReviewRisk {
			review = append(review, fmt.Sprintf("phone: risk score %d", *phone.Score))
		}
	}
	if ip != nil && phone != nil && ip.OK && phone.OK {
		ipCC := strings.ToUpper(stringAt(ip.object(), "location.country_code"))
		phCC := strings.ToUpper(jsonString(phone.object(), "country"))
		if ipCC != "" && phCC != "" && ipCC != phCC {
			review = append(review, fmt.Sprintf("country mismatch: IP in %s, phone from %s", ipCC, phCC))
		}
	}
	switch {
	case len(block) > 0:
		return "block", append(block, review...)
	case len(review) > 0:
		return "review", review
	}
	return "allow", []string{}
}

func newNovelSignupCmd(flags *rootFlags) *cobra.Command {
	var flagEmail, flagIP, flagPhone, flagReuseWithin string
	var flagSMTP, flagFull bool
	var flagBlockThreat, flagReviewThreat, flagReviewRisk int

	cmd := &cobra.Command{
		Use:   "signup",
		Short: "One allow, review or block verdict for a sign-up from its email, IP and optional phone, with the reasons that drove it.",
		Long: `Use this command for one sign-up (an email, optionally with IP and phone) to
get one allow/review/block verdict with reasons. Do NOT use this command for
a list of emails; use 'clean' instead.

The email, IP and phone checks run in parallel (email 3 credits, or 5 with
--smtp; IP 2; phone 1). The decision:
  block   disposable or undeliverable email, Tor exit, known abuser or bogon
          IP, IP threat score at or above --block-threat, invalid or
          disposable phone
  review  VPN, proxy, datacenter or crawler IP, relay domain, possible typo,
          role account, risk scores at or above --review-risk, spam, virtual
          or threat-flagged phone, IP and phone in different countries, or a
          check that failed
  allow   none of the above
An answer for the same value stored within --reuse-within is reused for free.`,
		Example: strings.Trim(`
  veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --agent
  veille-pp-cli signup --email jane.doe@example.com --ip 8.8.8.8 --phone +33612345678 --json --select decision,reasons`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":      "true",
			"pp:data-source":     "live",
			"pp:happy-args":      "--email=jane.doe@example.com;--ip=8.8.8.8",
			"pp:live-happy-path": "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && !hasChangedLocalFlags(cmd) && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "signup")
			}
			if len(args) > 0 {
				return usageErr(fmt.Errorf("signup takes flags, not arguments: --email, --ip, --phone"))
			}
			if strings.TrimSpace(flagEmail+flagIP+flagPhone) == "" {
				return usageErr(fmt.Errorf("signup needs at least one of --email, --ip or --phone"))
			}
			maxAge, err := parseMaxAge("reuse-within", flagReuseWithin, flags.noCache)
			if err != nil {
				return err
			}
			if v := strings.TrimSpace(flagPhone); v != "" && !strings.HasPrefix(normalizeInput("phone", v), "+") {
				// A national-format number is a caller mistake, not a risk signal.
				return usageErr(fmt.Errorf("--phone needs the international E.164 form with its country code, e.g. +33612345678"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := workCtx(cmd, flags)
			defer cancel()
			emailKind := "email"
			if flagSMTP {
				emailKind = "emailq"
			}
			type job struct {
				kind, value string
				dst         **checkResult
			}
			view := signupView{}
			jobs := make([]job, 0, 3)
			if v := strings.TrimSpace(flagEmail); v != "" {
				jobs = append(jobs, job{emailKind, v, &view.Email})
			}
			if v := strings.TrimSpace(flagIP); v != "" {
				jobs = append(jobs, job{"ip", v, &view.IP})
			}
			if v := strings.TrimSpace(flagPhone); v != "" {
				jobs = append(jobs, job{"phone", v, &view.Phone})
			}
			results := make([]checkResult, len(jobs))
			runPool(len(jobs), len(jobs), nil, func(i int) {
				results[i] = runCheck(ctx, c, jobs[i].kind, jobs[i].value, nil, maxAge, "signup")
			})
			for i, j := range jobs {
				r := results[i]
				if r.fatal != nil {
					return classifyAPIError(cmd.OutOrStdout(), r.fatal, flags)
				}
				view.Credits += r.Credits
				*j.dst = &results[i]
			}
			view.Decision, view.Reasons = decideSignup(view.Email, view.IP, view.Phone,
				signupThresholds{BlockThreat: flagBlockThreat, ReviewThreat: flagReviewThreat, ReviewRisk: flagReviewRisk})
			if !flagFull {
				for _, r := range []*checkResult{view.Email, view.IP, view.Phone} {
					if r != nil {
						r.Data = nil
					}
				}
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				w := cmd.OutOrStdout()
				fmt.Fprintf(w, "%s\n", strings.ToUpper(view.Decision))
				for _, r := range view.Reasons {
					fmt.Fprintf(w, "  - %s\n", terminalText(w, r))
				}
				for _, r := range []*checkResult{view.Email, view.IP, view.Phone} {
					if r == nil {
						continue
					}
					note := ""
					if r.Reused {
						note = " (reused)"
					}
					fmt.Fprintf(w, "%-6s %-32s %s%s\n", r.Kind, terminalText(w, r.Input), terminalText(w, firstNonEmpty(r.Verdict, r.Skipped, r.Error)), note)
				}
				fmt.Fprintf(w, "credits: %d\n", view.Credits)
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), view, flags)
		},
	}
	cmd.Flags().StringVar(&flagEmail, "email", "", "Email address given at sign-up")
	cmd.Flags().StringVar(&flagIP, "ip", "", "IP address the sign-up came from")
	cmd.Flags().StringVar(&flagPhone, "phone", "", "Phone number given at sign-up, in E.164 form such as +33612345678")
	cmd.Flags().BoolVar(&flagSMTP, "smtp", false, "Also probe the mailbox over SMTP (emailq engine, 5 credits instead of 3)")
	cmd.Flags().StringVar(&flagReuseWithin, "reuse-within", "24h", "Reuse a stored answer younger than this instead of paying again (0 = always call)")
	cmd.Flags().IntVar(&flagBlockThreat, "block-threat", maliciousScore, "Block when the IP threat score is at or above this")
	cmd.Flags().IntVar(&flagReviewThreat, "review-threat", suspectScore, "Review when the IP threat score is at or above this")
	cmd.Flags().IntVar(&flagReviewRisk, "review-risk", riskyScore, "Review when the email or phone risk score is at or above this")
	cmd.Flags().BoolVar(&flagFull, "full", false, "Include the full API answer of each check")
	return cmd
}
