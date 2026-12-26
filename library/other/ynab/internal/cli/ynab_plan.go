// Copyright 2026 mikesnowbie and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/other/ynab/internal/cliutil"
)

// defaultPlanFile is where `plans use` remembers the chosen plan. It holds a
// plan id only, never a name or any budget data. It lives in the CLI's config
// directory so --home, YNAB_HOME and YNAB_CONFIG_DIR relocate it too.
func defaultPlanFile() (string, error) {
	dir, err := cliutil.ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "default-plan.json"), nil
}

type storedPlan struct {
	PlanID string `json:"plan_id"`
}

func readStoredPlanID() string {
	path, err := defaultPlanFile()
	if err != nil {
		return ""
	}
	raw, err := os.ReadFile(path) // #nosec G304 -- fixed file name under the CLI's own config directory.
	if err != nil {
		return ""
	}
	var sp storedPlan
	if json.Unmarshal(raw, &sp) != nil {
		return ""
	}
	return strings.TrimSpace(sp.PlanID)
}

func writeStoredPlanID(id string) (string, error) {
	path, err := defaultPlanFile()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	raw, err := json.Marshal(storedPlan{PlanID: id})
	if err != nil {
		return "", err
	}
	return path, os.WriteFile(path, raw, 0o600)
}

// resolvePlanID maps a --plan value to the id sent to YNAB. An explicit id is
// used as given. "last-used" (the flag default) or empty resolves to the plan
// saved by `plans use` when there is one, and otherwise stays "last-used", so
// a user with several plans can pin one instead of getting whichever YNAB
// last opened.
func resolvePlanID(flag string) string {
	flag = strings.TrimSpace(flag)
	if flag != "" && flag != "last-used" {
		return flag
	}
	if stored := readStoredPlanID(); stored != "" {
		return stored
	}
	return "last-used"
}
