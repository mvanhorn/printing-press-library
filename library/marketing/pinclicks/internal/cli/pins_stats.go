package cli

// pp:data-source live
import (
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

var pinIDRE = regexp.MustCompile(`^[0-9]+$`)

func normalizePinInput(s string) (string, error) {
	if pinIDRE.MatchString(s) {
		return "https://www.pinterest.com/pin/" + s + "/", nil
	}
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || (u.Host != "pinterest.com" && u.Host != "www.pinterest.com") || !strings.HasPrefix(u.Path, "/pin/") || len(strings.Trim(strings.TrimPrefix(u.Path, "/pin/"), "/")) == 0 {
		return "", fmt.Errorf("invalid pin input %q: expected a numeric id or https://www.pinterest.com/pin/ URL", s)
	}
	return s, nil
}
func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		parent, _, _ := root.Find([]string{"pins"})
		if parent == nil {
			return
		}
		parent.AddCommand(newPinsStatsCmd(flags))
	})
}
func newPinsStatsCmd(flags *rootFlags) *cobra.Command {
	var file string
	cmd := &cobra.Command{Use: "stats [pin-url-or-id...]", Short: "Get statistics for Pinterest pins",
		Example: "  pinclicks-pp-cli pins stats 191051209189753405\n  pinclicks-pp-cli pins stats https://www.pinterest.com/pin/191051209189753405/ --json --select title,saves,pin_score,visual_annotation\n  pinclicks-pp-cli pins stats --file pins.txt", Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "pin=191051209189753405"}, RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && file == "" && !flags.dryRun {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "pins stats")
			}
			items := append([]string{}, args...)
			if file != "" {
				var b []byte
				var e error
				if file == "-" {
					b, e = io.ReadAll(io.LimitReader(cmd.InOrStdin(), 1<<20))
				} else {
					var f *os.File
					f, e = os.Open(file) // #nosec G304 -- user-supplied --file is the intended input
					if e == nil {
						defer f.Close()
						b, e = io.ReadAll(io.LimitReader(f, 1<<20))
					}
				}
				if e != nil {
					return e
				}
				if len(b) >= 1<<20 {
					return usageErr(fmt.Errorf("pin input file exceeds 1 MiB limit"))
				}
				for _, line := range strings.Split(string(b), "\n") {
					if strings.TrimSpace(line) != "" {
						items = append(items, strings.TrimSpace(line))
					}
				}
			}
			if len(items) == 0 {
				return usageErr(fmt.Errorf("at least one pin input is required"))
			}
			urls := make([]string, 0, len(items))
			for _, v := range items {
				u, e := normalizePinInput(v)
				if e != nil {
					return usageErr(e)
				}
				urls = append(urls, u)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, e := flags.newClient()
			if e != nil {
				return e
			}
			pins := []map[string]any{}
			for i := 0; i < len(urls); i += 50 {
				end := i + 50
				if end > len(urls) {
					end = len(urls)
				}
				batch, e := fetchPinStats(ctx, c, urls[i:end])
				if e != nil {
					return e
				}
				pins = append(pins, batch...)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				rows := make([][]string, 0, len(pins))
				for _, p := range pins {
					row := make([]string, 0, 7)
					for _, k := range []string{"id", "title", "saves", "total_repins", "pin_score", "category", "domain"} {
						row = append(row, fmt.Sprint(p[k]))
					}
					rows = append(rows, row)
				}
				return flags.printTable(cmd, []string{"id", "title", "saves", "total_repins", "pin_score", "category", "domain"}, rows)
			}
			return printJSONFiltered(cmd.OutOrStdout(), pins, flags)
		}}
	cmd.Flags().StringVar(&file, "file", "", "read pin inputs from a file, one per line; - reads stdin")
	return cmd
}
