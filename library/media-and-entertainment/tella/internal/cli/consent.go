package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/tella/internal/client"
	"github.com/spf13/cobra"
)

func readConsentBody(cmd *cobra.Command, stdin bool, raw string) (map[string]any, error) {
	if stdin {
		if cmd.Flags().Changed("body-json") {
			return nil, usageErr(fmt.Errorf("choose --stdin or --body-json"))
		}
		b, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return nil, err
		}
		raw = string(b)
	}
	var fields map[string]any
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || fields == nil {
		return nil, usageErr(fmt.Errorf("expected a JSON object"))
	}
	return fields, nil
}

func editingAgent(fields map[string]any) map[string]any {
	editing, _ := fields["automatedEditing"].(map[string]any)
	agent, _ := editing["agent"].(map[string]any)
	return agent
}
func editingAgentConsent(cmd *cobra.Command, c *client.Client, fields map[string]any) (bool, error) {
	agent := editingAgent(fields)
	_, prompt := agent["prompt"]
	_, skills := agent["skills"]
	if agent["enabled"] == true {
		return true, nil
	}
	if !prompt && !skills || c.DryRun {
		return false, nil
	}
	raw, err := c.GetNoCache(cmd.Context(), "/v1/account/video-defaults", nil)
	if err != nil {
		return false, err
	}
	var defaults map[string]any
	if err = json.Unmarshal(raw, &defaults); err != nil {
		return false, err
	}
	enabled, ok := editingAgent(defaults)["enabled"].(bool)
	if !ok {
		return false, fmt.Errorf("cannot verify current editing agent setting")
	}
	return enabled, nil
}

func explicitConsent(cmd *cobra.Command, flags *rootFlags) bool {
	_, fromProfile := profileAppliedFlagNames["yes"]
	return !fromProfile && flags.yes && cmd.Flags().Changed("yes")
}

func requireConsent(cmd *cobra.Command, flags *rootFlags, c *client.Client, paid bool) (func(), error) {
	if flags.dryRun {
		return func() {}, nil
	}
	if requiredInputWaived() || !explicitConsent(cmd, flags) {
		return nil, usageErr(fmt.Errorf("%s requires explicit --yes; --agent does not grant consent", cmd.CommandPath()))
	}
	if !paid {
		return func() {}, nil
	}
	report := func(when string) (float64, bool) {
		raw, err := c.GetNoCache(cmd.Context(), "/v1/account", nil)
		if err != nil {
			return 0, false
		}
		balance, err := accountBalance(raw)
		if err != nil {
			return 0, false
		}
		fmt.Fprintf(cmd.ErrOrStderr(), "Agent credits %s: %g\n", when, balance)
		return balance, true
	}
	if balance, ok := report("before"); ok && balance <= 0 {
		return nil, fmt.Errorf("no agent credits available (balance %g)", balance)
	}
	return func() { report("after") }, nil
}
