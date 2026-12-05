// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"fmt"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/rijksmuseum/internal/cliutil"
)

type histogramBucket struct {
	Bucket string `json:"bucket"`
	Query  string `json:"query"`
	Count  int    `json:"count"`
}

type histogramView struct {
	By            string            `json:"by"`
	Filters       map[string]string `json:"filters"`
	Buckets       []histogramBucket `json:"buckets"`
	Total         int               `json:"total_counted"`
	FetchFailures []FetchFailure    `json:"fetch_failures,omitempty"`
}

// histogramBuckets returns (label, param key, param value) per bucket.
func histogramBuckets(by string, from, to int, values []string) ([][3]string, error) {
	out := make([][3]string, 0)
	switch by {
	case "year":
		for y := from; y <= to; y++ {
			out = append(out, [3]string{fmt.Sprint(y), "creationDate", fmt.Sprint(y)})
		}
	case "decade":
		for d := from - from%10; d <= to; d += 10 {
			if d < 1000 || d > 9990 {
				return nil, fmt.Errorf("decade buckets need 4-digit years (got %d)", d)
			}
			out = append(out, [3]string{fmt.Sprintf("%ds", d), "creationDate", fmt.Sprintf("%d?", d/10)})
		}
	case "century":
		for c := from - from%100; c <= to; c += 100 {
			if c < 1000 || c > 9900 {
				return nil, fmt.Errorf("century buckets need 4-digit years (got %d)", c)
			}
			out = append(out, [3]string{fmt.Sprintf("%ds", c), "creationDate", fmt.Sprintf("%d??", c/100)})
		}
	case "type", "material", "technique":
		if len(values) == 0 {
			return nil, fmt.Errorf("--by %s needs --values, e.g. --values painting,print,drawing", by)
		}
		for _, v := range values {
			out = append(out, [3]string{v, by, v})
		}
	default:
		return nil, fmt.Errorf("--by must be one of year, decade, century, type, material, technique")
	}
	return out, nil
}

func newNovelCollectionHistogramCmd(flags *rootFlags) *cobra.Command {
	var f searchFilters
	var by, valuesCSV string
	var from, to, maxBuckets, concurrency int
	cmd := &cobra.Command{
		Use:   "histogram",
		Short: "Count objects per decade, century, or per value of type, material, or technique for any filter.",
		Long: "The search API has no facets. This issues one count-only search per bucket (creationDate wildcards such as 163? " +
			"for decades, or one value per --values entry) and reads the reported total. No records are downloaded.",
		Example: strings.Trim(`
  rijksmuseum-pp-cli collection histogram --creator Rembrandt --by decade --from 1620 --to 1670 --agent
  rijksmuseum-pp-cli collection histogram --creator Vermeer --by type --values painting,print,drawing`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "--creator=Vermeer;--by=century;--from=1600;--to=1700"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if err := f.validate(); err != nil {
				return err
			}
			if from > to {
				return usageErr(fmt.Errorf("--from (%d) must be <= --to (%d)", from, to))
			}
			var values []string
			for _, v := range strings.Split(valuesCSV, ",") {
				if v = strings.TrimSpace(v); v != "" {
					values = append(values, v)
				}
			}
			if step := map[string]int{"year": 1, "decade": 10, "century": 100}[by]; step > 0 && to >= from && (to-from)/step+1 > maxBuckets {
				return usageErr(fmt.Errorf("%s range %d-%d exceeds --max-buckets %d; narrow --from/--to or use a coarser --by", by, from, to, maxBuckets))
			}
			buckets, err := histogramBuckets(by, from, to, values)
			if err != nil {
				return usageErr(err)
			}
			if len(buckets) > maxBuckets {
				return usageErr(fmt.Errorf("%d buckets exceeds --max-buckets %d; narrow --from/--to or use a coarser --by", len(buckets), maxBuckets))
			}
			base := f.params()
			if (by == "year" || by == "decade" || by == "century") && base["creationDate"] != "" {
				return usageErr(fmt.Errorf("--creation-date conflicts with --by %s; use --from/--to", by))
			}
			if (by == "type" || by == "material" || by == "technique") && base[by] != "" {
				return usageErr(fmt.Errorf("--%s conflicts with --by %s; list the buckets with --values instead", by, by))
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "collection histogram")
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if concurrency < 1 {
				concurrency = 1
			}
			if cliutil.IsDogfoodEnv() && concurrency > 4 {
				concurrency = 4
			}
			counts := make([]int, len(buckets))
			errs := make([]error, len(buckets))
			sem := make(chan struct{}, concurrency)
			var wg sync.WaitGroup
			for i, b := range buckets {
				wg.Add(1)
				go func(i int, b [3]string) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					p := map[string]string{}
					for k, v := range base {
						p[k] = v
					}
					p[b[1]] = b[2]
					counts[i], errs[i] = searchTotal(ctx, c, p)
				}(i, b)
			}
			wg.Wait()
			view := histogramView{By: by, Filters: base, Buckets: make([]histogramBucket, 0, len(buckets))}
			for i, b := range buckets {
				if errs[i] != nil {
					view.FetchFailures = append(view.FetchFailures, FetchFailure{ID: b[0], Error: errs[i].Error()})
					continue
				}
				view.Buckets = append(view.Buckets, histogramBucket{Bucket: b[0], Query: b[1] + "=" + b[2], Count: counts[i]})
				view.Total += counts[i]
			}
			if len(view.FetchFailures) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %d of %d bucket queries failed; total counts the remaining %d\n", len(view.FetchFailures), len(buckets), len(view.Buckets))
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return printJSONFiltered(cmd.OutOrStdout(), view, flags)
			}
			maxC := 0
			for _, b := range view.Buckets {
				if b.Count > maxC {
					maxC = b.Count
				}
			}
			for _, b := range view.Buckets {
				bar := 0
				if maxC > 0 {
					bar = b.Count * 40 / maxC
				}
				fmt.Fprintf(cmd.OutOrStdout(), "%-12s %7d %s\n", b.Bucket, b.Count, strings.Repeat("#", bar))
			}
			fmt.Fprintf(cmd.OutOrStdout(), "%-12s %7d\n", "total", view.Total)
			return nil
		},
	}
	cmd.Flags().StringVar(&f.title, "title", "", "Title keywords, e.g. Nachtwacht (keyword match on actual titles)")
	cmd.Flags().StringVar(&f.creator, "creator", "", "Creator name, e.g. Rembrandt van Rijn")
	cmd.Flags().StringVar(&f.typ, "type", "", "Object type, e.g. painting or schilderij")
	cmd.Flags().StringVar(&f.material, "material", "", "Material, e.g. canvas")
	cmd.Flags().StringVar(&f.technique, "technique", "", "Technique, e.g. etching")
	cmd.Flags().StringVar(&f.creationDate, "creation-date", "", "Creation year or period with wildcards, e.g. 1642 or 16??")
	cmd.Flags().StringVar(&f.description, "description", "", "Keywords in the object's description")
	cmd.Flags().StringVar(&f.aboutActor, "about-actor", "", "Person or group the object depicts or is about")
	cmd.Flags().StringVar(&f.imageAvailable, "image-available", "", "Only objects with (true) or without (false) a digital image")
	cmd.Flags().StringVar(&f.memberOfSetID, "member-of-set-id", "", "Set ID the object belongs to, e.g. https://id.rijksmuseum.nl/260251")
	cmd.Flags().StringVar(&f.objectNumber, "object-number", "", "Object number, e.g. SK-C-5; supports wildcards like SK-C-5*")
	cmd.Flags().StringVar(&by, "by", "decade", "Bucket by year, decade, century, type, material, or technique")
	cmd.Flags().IntVar(&from, "from", 1600, "First year for year/decade/century buckets")
	cmd.Flags().IntVar(&to, "to", 1700, "Last year for year/decade/century buckets")
	cmd.Flags().StringVar(&valuesCSV, "values", "", "Comma-separated values for --by type|material|technique")
	cmd.Flags().IntVar(&maxBuckets, "max-buckets", 60, "Refuse to run more than this many bucket queries")
	cmd.Flags().IntVar(&concurrency, "concurrency", 6, "Parallel count queries")
	return cmd
}
