package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/monitoring/ismywebsitepostquantum/internal/client"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newDiffCmd(flags))
	})
}

const hostedScannerURL = "https://ismywebsitepostquantum.vercel.app"

func reportCheckError(cmd *cobra.Command, flags *rootFlags, c *client.Client, domain string, err error) error {
	var response *client.APIError
	if strings.TrimRight(c.RequestBaseURL(), "/") == hostedScannerURL &&
		errors.As(err, &response) && response.StatusCode == http.StatusForbidden &&
		strings.Contains(response.Body, "Submit this domain in the web app to run a fresh check") {
		scanURL := hostedScannerURL + "/?" + url.Values{"domain": {domain}}.Encode()
		classified := apiErr(fmt.Errorf("no recent public report for %q (HTTP 403); open %s to scan and export its JSON", domain, scanURL))
		writeAPIErrorEnvelope(cmd.OutOrStdout(), flags, classified, ExitCode(classified))
		return classified
	}
	return classifyAPIError(cmd.OutOrStdout(), err, flags)
}

type snapshot struct {
	domain    string
	timestamp string
	fields    map[string]any
}

func readSnapshot(path string) (snapshot, error) {
	const maxReportBytes = 1 << 20
	info, err := os.Stat(path)
	if err != nil {
		return snapshot{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxReportBytes {
		return snapshot{}, fmt.Errorf("%q must be a regular report file of at most 1 MiB", path)
	}
	file, err := os.Open(path) // #nosec G304 -- The CLI arguments explicitly identify the local reports to read.
	if err != nil {
		return snapshot{}, err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return snapshot{}, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxReportBytes {
		return snapshot{}, fmt.Errorf("%q must be a regular report file of at most 1 MiB", path)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxReportBytes+1))
	if err != nil {
		return snapshot{}, err
	}
	if len(raw) > maxReportBytes {
		return snapshot{}, fmt.Errorf("%q exceeds the 1 MiB report limit", path)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return snapshot{}, fmt.Errorf("%q: invalid JSON: %w", path, err)
	}
	if results, ok := fields["results"].(map[string]any); ok {
		fields = results
	}
	domain, _ := fields["domain"].(string)
	timestamp, _ := fields["scannedAt"].(string)
	_, err = time.Parse(time.RFC3339Nano, timestamp)
	score, ok := fields["overallScore"].(float64)
	if strings.TrimSpace(domain) == "" || err != nil || !ok || score < 0 || score > 100 || score != float64(int(score)) {
		return snapshot{}, fmt.Errorf("%q must contain a report with domain, scannedAt, and an integer overallScore between 0 and 100", path)
	}
	for _, field := range []string{"traffic", "certificates", "raw"} {
		if _, ok := fields[field].(map[string]any); !ok {
			return snapshot{}, fmt.Errorf("%q is missing the %s object; save a full report with check --json", path, field)
		}
	}
	return snapshot{domain: domain, timestamp: timestamp, fields: fields}, nil
}

func snapshotField(fields map[string]any, path string) (any, bool) {
	pillar, key, nested := strings.Cut(path, ".")
	if nested {
		fields, _ = fields[pillar].(map[string]any)
	} else {
		key = pillar
	}
	value, present := fields[key]
	return value, present
}

func compareSnapshots(before, after snapshot) (map[string]any, error) {
	if !strings.EqualFold(before.domain, after.domain) {
		return nil, fmt.Errorf("reports must describe the same domain; got %q and %q", before.domain, after.domain)
	}
	fields := []string{
		"overallScore", "grade", "traffic.score", "traffic.status",
		"certificates.score", "certificates.status", "raw.tlsVersion",
		"raw.minTlsVersion", "raw.keyExchangeGroup", "raw.authorized",
	}
	changes := make([]map[string]any, 0, len(fields))
	for _, field := range fields {
		oldValue, hadOld := snapshotField(before.fields, field)
		newValue, hasNew := snapshotField(after.fields, field)
		if hadOld == hasNew && reflect.DeepEqual(oldValue, newValue) {
			continue
		}
		change := map[string]any{"field": field}
		if hadOld {
			change["before"] = oldValue
		}
		if hasNew {
			change["after"] = newValue
		}
		changes = append(changes, change)
	}
	return map[string]any{
		"domain":          after.domain,
		"beforeScannedAt": before.timestamp,
		"afterScannedAt":  after.timestamp,
		"changes":         changes,
	}, nil
}

// pp:data-source local
func newDiffCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "diff <before.json> <after.json>",
		Short:       "Compare two saved reports for the same domain",
		Long:        "Compare scores and observed TLS settings from two full JSON reports. Accepts upstream JSON and the check command's JSON envelope.",
		Example:     "  ismywebsitepostquantum-pp-cli diff testdata/before.json testdata/after.json --json",
		Annotations: map[string]string{"pp:data-source": "local", "pp:requires-input": "true", "pp:happy-args": "testdata/before.json testdata/after.json", "mcp:read-only": "true", "mcp:hidden": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "compare two saved reports")
			}
			if len(args) == 0 && !flags.asJSON {
				return cmd.Help()
			}
			if len(args) != 2 {
				return usageErr(fmt.Errorf("provide two report files: %s", cmd.UseLine()))
			}
			before, err := readSnapshot(args[0])
			if err != nil {
				return usageErr(err)
			}
			after, err := readSnapshot(args[1])
			if err != nil {
				return usageErr(err)
			}
			result, err := compareSnapshots(before, after)
			if err != nil {
				return usageErr(err)
			}
			// Keep sparse change values even when most rows omit one side.
			return printJSONFilteredKeep(cmd.OutOrStdout(), result, flags,
				"domain", "beforeScannedAt", "afterScannedAt", "changes", "field", "before", "after")
		},
	}
}
