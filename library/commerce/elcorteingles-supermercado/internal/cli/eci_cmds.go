// Copyright 2026 André Lamelas and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: absorbed shopping commands (products search/browse, cart
// add/set/clear/add-list, lists add/remove/rename/to-cart).

package cli

import (
	"fmt"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/client"
	"github.com/mvanhorn/printing-press-library/library/commerce/elcorteingles-supermercado/internal/store"
)

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		for _, sub := range root.Commands() {
			switch sub.Name() {
			case "products":
				addNovelCommandIfAbsent(sub, newProductsSearchCmd(flags))
				addNovelCommandIfAbsent(sub, newProductsBrowseCmd(flags))
			case "cart":
				addNovelCommandIfAbsent(sub, newCartAddCmd(flags))
				addNovelCommandIfAbsent(sub, newCartSetCmd(flags))
				addNovelCommandIfAbsent(sub, newCartClearCmd(flags))
				addNovelCommandIfAbsent(sub, newCartAddListCmd(flags))
			case "lists":
				addNovelCommandIfAbsent(sub, newListsAddCmd(flags))
				addNovelCommandIfAbsent(sub, newListsRemoveCmd(flags))
				addNovelCommandIfAbsent(sub, newListsRenameCmd(flags))
				addNovelCommandIfAbsent(sub, newListsToCartCmd(flags))
			}
		}
	})
}

// eciClient returns a client that performs real reads even under --dry-run;
// hand-written write commands gate their own writes on flags.dryRun so a
// dry run still previews product resolution.
func eciClient(flags *rootFlags) (*client.Client, error) {
	c, err := flags.newClient()
	if err != nil {
		return nil, err
	}
	c.DryRun = false
	return c, nil
}

// harnessDryRun short-circuits verify's mock --dry-run probes before any IO.
func harnessDryRun(flags *rootFlags) bool { return dryRunOK(flags) && requiredInputWaived() }

// ledger opens the local store; failures degrade to no ledger.
func ledger(cmd *cobra.Command) *store.Store {
	db, err := openLedger(cmd.Context())
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "warning: local ledger unavailable: %v\n", err)
		return nil
	}
	return db
}

func closeLedger(db *store.Store) {
	if db != nil {
		_ = db.Close()
	}
}

func eur(f float64) string {
	return strings.Replace(strconv.FormatFloat(f, 'f', 2, 64), ".", ",", 1) + " €"
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func printProducts(cmd *cobra.Command, flags *rootFlags, ps []eciProduct) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), ps, flags)
	}
	if len(ps) == 0 {
		fmt.Fprintln(cmd.OutOrStdout(), "No products found.")
		return nil
	}
	tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tPRODUCT\tBRAND\tPRICE\tUNIT PRICE\tPROMO")
	for _, p := range ps {
		promo := ""
		if p.OnPromo {
			promo = "was " + eur(p.Price)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s/%s\t%s\n", p.ID, trunc(p.Description, 50), p.Brand, eur(p.SalePrice), eur(p.UnitPrice), p.Unit, promo)
	}
	return tw.Flush()
}

func newProductsSearchCmd(flags *rootFlags) *cobra.Command {
	var page, limit int
	cmd := &cobra.Command{
		Use:         "search <query>",
		Short:       "Search supermarket products by text (price, unit price, promo)",
		Example:     "  elcorteingles-supermercado-pp-cli products search \"leite meio gordo\" --limit 5",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "query=leite"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "products search")
			}
			q := strings.TrimSpace(strings.Join(args, " "))
			if q == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<query> is required, e.g. products search \"azeite\""))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ps, err := eciSearch(cmd.Context(), c, q, page)
			if err != nil {
				return eciErr(err)
			}
			db := ledger(cmd)
			recordProducts(db, ps)
			closeLedger(db)
			if limit > 0 && len(ps) > limit {
				ps = ps[:limit]
			}
			return printProducts(cmd, flags, ps)
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "Results page (24 products per page)")
	cmd.Flags().IntVar(&limit, "limit", 24, "Maximum products to return")
	return cmd
}

func newProductsBrowseCmd(flags *rootFlags) *cobra.Command {
	var page, limit int
	cmd := &cobra.Command{
		Use:         "browse <category-path>",
		Short:       "List products in a supermarket category, e.g. 'frescos/frutas'",
		Example:     "  elcorteingles-supermercado-pp-cli products browse lacticinios-e-ovos/leite --limit 10",
		Annotations: map[string]string{"mcp:read-only": "true", "pp:data-source": "live", "pp:happy-args": "category=lacticinios-e-ovos"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "products browse")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<category-path> is required (the part after /supermercado/ in a category URL)"))
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ps, err := eciBrowse(cmd.Context(), c, args[0], page)
			if err != nil {
				return eciErr(err)
			}
			db := ledger(cmd)
			recordProducts(db, ps)
			closeLedger(db)
			if limit > 0 && len(ps) > limit {
				ps = ps[:limit]
			}
			return printProducts(cmd, flags, ps)
		},
	}
	cmd.Flags().IntVar(&page, "page", 1, "Results page")
	cmd.Flags().IntVar(&limit, "limit", 24, "Maximum products to return")
	return cmd
}

// ---- cart writes ----

type writeResult struct {
	Action  string        `json:"action"`
	DryRun  bool          `json:"dry_run"`
	Results []matchResult `json:"results"`
	Written int           `json:"written"`
	Skipped int           `json:"skipped"`
	Errors  []string      `json:"errors,omitempty"`
	Cart    *cartView     `json:"cart,omitempty"`
}

func printWrite(cmd *cobra.Command, flags *rootFlags, r writeResult) error {
	if r.Results == nil {
		r.Results = []matchResult{}
	}
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), r, flags)
	}
	w := cmd.OutOrStdout()
	verb := "added"
	if r.DryRun {
		verb = "would add"
	}
	for _, m := range r.Results {
		switch {
		case m.Outcome == "failed":
			fmt.Fprintf(w, "✗ %-28s failed: %s\n", trunc(m.Line, 28), m.Error)
		case m.Best == nil:
			fmt.Fprintf(w, "✗ %-28s no match\n", trunc(m.Line, 28))
		case m.Outcome == "skipped":
			fmt.Fprintf(w, "- %-28s skipped (%s) %s\n", trunc(m.Line, 28), m.Status, trunc(m.Best.Description, 45))
		default:
			flag := ""
			if m.Status == "ambiguous" {
				flag = "  (ambiguous - check)"
			}
			note := ""
			if m.QtyNote != "" {
				note = " [" + m.QtyNote + "]"
			}
			fmt.Fprintf(w, "✓ %-28s %s %g × %s (%s)%s%s\n", trunc(m.Line, 28), verb, m.Qty, trunc(m.Best.Description, 45), eur(m.Best.SalePrice), note, flag)
		}
	}
	for _, e := range r.Errors {
		fmt.Fprintln(w, "error:", e)
	}
	if r.DryRun {
		fmt.Fprintln(w, "dry-run: nothing written; drop --dry-run to apply")
	} else {
		fmt.Fprintf(w, "%d written, %d skipped\n", r.Written, r.Skipped)
	}
	return nil
}

// finishWrite prints per-item outcomes and fails the command when any
// requested item was not written, so an agent never treats a partial order
// as done.
func finishWrite(cmd *cobra.Command, flags *rootFlags, res writeResult) error {
	perr := printWrite(cmd, flags, res)
	if len(res.Errors) == 0 || flags.dryRun && len(res.Results) > 0 {
		return perr
	}
	return eciErr(fmt.Errorf("%d item(s) not written (%d written): %s", len(res.Errors), res.Written, strings.Join(res.Errors, "; ")))
}

// addLines resolves free-text lines and writes them to the cart or a list.
func addLines(cmd *cobra.Command, flags *rootFlags, lines []string, listID string, strict bool) error {
	c, err := eciClient(flags)
	if err != nil {
		return err
	}
	db := ledger(cmd)
	defer closeLedger(db)
	hist := purchaseHistory(db)
	target := "cart"
	if listID != "" {
		target = "list"
	}
	res := writeResult{Action: target + " add", DryRun: flags.dryRun, Results: make([]matchResult, 0, len(lines))}
	for _, line := range lines {
		var m matchResult
		if f := strings.Fields(line); len(f) > 0 && (looksLikeProductID(f[0]) || len(f) > 1 && looksLikeProductID(f[1])) {
			// "<id>", "<id> 3" or "3 <id>"
			id, rest := f[0], strings.Join(f[1:], " ")
			if !looksLikeProductID(id) {
				id, rest = f[1], f[0]
			}
			req := itemRequest{Qty: 1}
			if rest != "" {
				q, perr := strconv.ParseFloat(strings.ReplaceAll(strings.Fields(rest)[0], ",", "."), 64)
				if perr != nil || q <= 0 || len(strings.Fields(rest)) > 1 {
					return usageErr(fmt.Errorf("%q: with a product id use '<id> <qty>' (e.g. B052020616600043 3)", line))
				}
				req.Qty = q
			}
			p, ferr := findProduct(cmd.Context(), c, db, id, "")
			if ferr != nil {
				res.Errors = append(res.Errors, ferr.Error())
				res.Results = append(res.Results, matchResult{Line: line, Query: id, Status: "unmatched", Outcome: "failed", Error: ferr.Error(), Candidates: []matchCandidate{}})
				res.Skipped++
				continue
			}
			m = matchResult{Line: line, Query: p.ID, Status: "matched", Best: &p, Qty: req.Qty, Candidates: []matchCandidate{}}
			m.Qty, m.QtyNote = normalizeQty(req, p)
		} else {
			var seen []eciProduct
			m, seen, err = resolveLine(cmd.Context(), c, line, hist, 3)
			if err != nil {
				// Keep going: earlier lines may already be written and must be reported.
				if res.Written == 0 && len(res.Results) == 0 && len(lines) == 1 {
					return eciErr(err)
				}
				res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", line, err))
				res.Results = append(res.Results, matchResult{Line: line, Status: "unmatched", Outcome: "failed", Error: err.Error(), Candidates: []matchCandidate{}})
				res.Skipped++
				continue
			}
			recordProducts(db, seen)
		}
		res.Results = append(res.Results, m)
		r := &res.Results[len(res.Results)-1]
		if m.Best == nil {
			r.Outcome, r.Error = "failed", "no matching product"
			res.Errors = append(res.Errors, fmt.Sprintf("%s: no matching product", m.Line))
			res.Skipped++
			continue
		}
		if listID != "" && m.Qty != 1 {
			// The site's shopping lists keep one of each product; preview and
			// live write both say so instead of reporting an unstored quantity.
			r.QtyNote = fmt.Sprintf("lists keep one of each product; quantity %g not stored", m.Qty)
			r.Qty, m.Qty = 1, 1
		}
		if strict && m.Status == "ambiguous" {
			r.Outcome = "skipped"
			res.Skipped++
			continue
		}
		if flags.dryRun {
			r.Outcome = "would add"
			continue
		}
		if listID != "" {
			err = eciAddToList(cmd.Context(), c, *m.Best, listID, m.Qty)
		} else {
			err = eciAddToCart(cmd.Context(), c, *m.Best, m.Qty)
		}
		if err != nil {
			r.Outcome, r.Error = "failed", err.Error()
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", m.Line, err))
			res.Skipped++
			continue
		}
		r.Outcome = "added"
		recordEvent(db, *m.Best, m.Qty, target)
		res.Written++
	}
	return finishWrite(cmd, flags, res)
}

func newCartAddCmd(flags *rootFlags) *cobra.Command {
	var qty float64
	cmd := &cobra.Command{
		Use:   "add <product-id|text>",
		Short: "Add one product to the cart by product id or free text (resolved via 'products match')",
		Example: strings.Trim(`
  elcorteingles-supermercado-pp-cli cart add "leite meio gordo" --qty 6 --dry-run
  elcorteingles-supermercado-pp-cli cart add B052020616600043`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart add")
			}
			text := strings.TrimSpace(strings.Join(args, " "))
			if text == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<product-id|text> is required"))
			}
			if qty > 0 {
				if f := strings.Fields(text); len(f) == 1 && looksLikeProductID(f[0]) {
					text = f[0] + " " + strconv.FormatFloat(qty, 'f', -1, 64)
				} else {
					text = strconv.FormatFloat(qty, 'f', -1, 64) + " " + text
				}
			}
			return addLines(cmd, flags, []string{text}, "", false)
		},
	}
	cmd.Flags().Float64Var(&qty, "qty", 0, "Quantity (units, or kg for weight-sold items)")
	return cmd
}

func newCartAddListCmd(flags *rootFlags) *cobra.Command {
	var strict bool
	cmd := &cobra.Command{
		Use:   "add-list <lines>",
		Short: "Add a free-text shopping list to the cart (one item per line or ';'), with a per-line report",
		Long: "Resolves each line (optional quantity like '2 kg laranjas' or '6 iogurtes') to a concrete product and adds it to the cart.\n" +
			"Use this command to put several items directly in the cart. Do NOT use it to save items for later; use 'lists add-text' instead.",
		Example:     "  elcorteingles-supermercado-pp-cli cart add-list \"leite meio gordo; 2 kg laranjas; azeite\" --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart add-list")
			}
			lines := splitLines(args)
			if len(lines) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<lines> is required"))
			}
			return addLines(cmd, flags, lines, "", strict)
		},
	}
	cmd.Flags().BoolVar(&strict, "strict", false, "Skip ambiguous lines instead of adding the best guess")
	return cmd
}

// findCartLine resolves a line id, product id, sales reference or a name
// fragment. A name matching several lines is an error, never a guess.
func findCartLine(cart cartView, ref string) (cartLine, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return cartLine{}, usageErr(fmt.Errorf("a cart line id or name is required"))
	}
	for _, l := range cart.Lines {
		if l.LineID == ref || l.ProductID == ref || l.SalesRef == ref {
			return l, nil
		}
	}
	want := stems(ref)
	var hits []cartLine
	for _, l := range cart.Lines {
		have := map[string]bool{}
		for _, t := range stems(l.Description + " " + l.Brand) {
			have[t] = true
		}
		all := len(want) > 0
		for _, t := range want {
			all = all && have[t]
		}
		if all {
			hits = append(hits, l)
		}
	}
	switch len(hits) {
	case 0:
		return cartLine{}, notFoundErr(fmt.Errorf("no cart line matches %q; see 'cart show'", ref))
	case 1:
		return hits[0], nil
	}
	names := make([]string, 0, len(hits))
	for _, h := range hits {
		names = append(names, h.LineID+" ("+h.Description+")")
	}
	return cartLine{}, usageErr(fmt.Errorf("%q matches %d cart lines; use a line id: %s", ref, len(hits), strings.Join(names, "; ")))
}

func newCartSetCmd(flags *rootFlags) *cobra.Command {
	var qty float64
	cmd := &cobra.Command{
		Use:   "set <line-id|product-id|name> --qty N",
		Short: "Change the quantity of a cart line (0 removes it); snaps to the product's sale increment",
		Example: strings.Trim(`
  elcorteingles-supermercado-pp-cli cart set leite --qty 2 --dry-run`, "\n"),
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart set")
			}
			if len(args) == 0 || !cmd.Flags().Changed("qty") {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("a cart line (id or name) and --qty are required"))
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			cart, err := eciGetCart(cmd.Context(), c)
			if err != nil {
				return eciErr(err)
			}
			line, err := findCartLine(cart, strings.Join(args, " "))
			if err != nil {
				return err
			}
			db := ledger(cmd)
			defer closeLedger(db)
			out := map[string]any{"line": line, "new_qty": qty, "dry_run": flags.dryRun}
			if qty <= 0 {
				out["action"] = "remove"
				if !flags.dryRun {
					if err := eciDeleteCartLine(cmd.Context(), c, line.LineID); err != nil {
						return eciErr(err)
					}
				}
				return printJSONOrLine(cmd, flags, out, fmt.Sprintf("removed %s", line.Description))
			}
			p, err := findProduct(cmd.Context(), c, db, line.ProductID, line.Description)
			if err != nil {
				return eciErr(err)
			}
			q, note := normalizeQty(itemRequest{Qty: qty}, p)
			out["action"], out["new_qty"], out["qty_note"] = "update", q, note
			if !flags.dryRun {
				if err := eciUpdateCart(cmd.Context(), c, p, line.LineID, q); err != nil {
					return eciErr(err)
				}
				recordEvent(db, p, q, "cart-set") // absolute qty: kept out of 'usual' averages
			}
			return printJSONOrLine(cmd, flags, out, fmt.Sprintf("%s: %g → %g %s", line.Description, line.Qty, q, note))
		},
	}
	cmd.Flags().Float64Var(&qty, "qty", 0, "New quantity (0 removes the line)")
	return cmd
}

func printJSONOrLine(cmd *cobra.Command, flags *rootFlags, v any, line string) error {
	if !wantsHumanTable(cmd.OutOrStdout(), flags) {
		return printJSONFiltered(cmd.OutOrStdout(), v, flags)
	}
	if flags.dryRun {
		line = "dry-run: would " + line
	}
	fmt.Fprintln(cmd.OutOrStdout(), line)
	return nil
}

func newCartClearCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "clear",
		Short:       "Remove every line from the cart (requires --yes)",
		Example:     "  elcorteingles-supermercado-pp-cli cart clear --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "cart clear")
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			cart, err := eciGetCart(cmd.Context(), c)
			if err != nil {
				return eciErr(err)
			}
			if !flags.dryRun && !flags.yes {
				return usageErr(fmt.Errorf("cart clear removes %d line(s); re-run with --yes to confirm or --dry-run to preview", len(cart.Lines)))
			}
			removed := 0
			if !flags.dryRun {
				// Line ids are positional (<cart>-1-N) and renumber after a
				// delete, so remove from the end.
				for i := len(cart.Lines) - 1; i >= 0; i-- {
					l := cart.Lines[i]
					if err := eciDeleteCartLine(cmd.Context(), c, l.LineID); err != nil {
						return eciErr(fmt.Errorf("removing %s: %w", l.Description, err))
					}
					removed++
				}
			}
			return printJSONOrLine(cmd, flags, map[string]any{"lines": len(cart.Lines), "removed": removed, "dry_run": flags.dryRun},
				fmt.Sprintf("clear %d cart line(s)", len(cart.Lines)))
		},
	}
	return cmd
}

// ---- list writes ----

func newListsAddCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "add <list> <product-id>",
		Short:       "Add a product (by id from 'products search') to a shopping list",
		Example:     "  elcorteingles-supermercado-pp-cli lists add \"Lista de compras\" B052020616600043 --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lists add")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<list> and <product-id> are required; for free text use 'lists add-text'"))
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			l, err := resolveList(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			return addLines(cmd, flags, args[1:], l.ID, false)
		},
	}
	return cmd
}

// findListItem resolves an item id or sales reference exactly, else a name
// containing every query word. Several name matches are an error, never a guess.
func findListItem(items []listItem, ref string) (*listItem, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return nil, usageErr(fmt.Errorf("an item id or name is required"))
	}
	for i, it := range items {
		if it.ItemID == ref || it.SalesRef == ref {
			return &items[i], nil
		}
	}
	want := stems(ref)
	var hits []int
	for i, it := range items {
		have := map[string]bool{}
		for _, t := range stems(it.Name) {
			have[t] = true
		}
		all := len(want) > 0
		for _, t := range want {
			all = all && have[t]
		}
		if all {
			hits = append(hits, i)
		}
	}
	switch len(hits) {
	case 0:
		return nil, notFoundErr(fmt.Errorf("no list item matches %q", ref))
	case 1:
		return &items[hits[0]], nil
	}
	names := make([]string, 0, len(hits))
	for _, i := range hits {
		names = append(names, items[i].ItemID+" ("+items[i].Name+")")
	}
	return nil, usageErr(fmt.Errorf("%q matches %d list items; use an item id: %s", ref, len(hits), strings.Join(names, "; ")))
}

func newListsRemoveCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "remove <list> <item-id|name>",
		Short:       "Remove an item from a shopping list by item id or name",
		Example:     "  elcorteingles-supermercado-pp-cli lists remove \"Lista de compras\" leite --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lists remove")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<list> and <item-id|name> are required"))
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			l, err := resolveList(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			items, _, err := eciGetListItems(cmd.Context(), c, l.ID)
			if err != nil {
				return eciErr(err)
			}
			ref := strings.Join(args[1:], " ")
			db := ledger(cmd)
			defer closeLedger(db)
			for i, it := range items {
				if p, ok := storedProduct(db, it.SalesRef); ok {
					items[i].Name = p.Description
				}
			}
			hit, err := findListItem(items, ref)
			if err != nil {
				return err
			}
			if !flags.dryRun {
				if err := eciRemoveFromList(cmd.Context(), c, l.ID, hit.ItemID); err != nil {
					return eciErr(err)
				}
			}
			return printJSONOrLine(cmd, flags, map[string]any{"list": l.Name, "removed": hit, "dry_run": flags.dryRun},
				fmt.Sprintf("remove %s from %s", hit.Name, l.Name))
		},
	}
	return cmd
}

func newListsRenameCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:         "rename <list> <new-name>",
		Short:       "Rename a shopping list (letters, digits and spaces only)",
		Example:     "  elcorteingles-supermercado-pp-cli lists rename \"Lista de compras\" \"Compras semana\" --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lists rename")
			}
			if len(args) < 2 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("<list> and <new-name> are required"))
			}
			name := strings.TrimSpace(strings.Join(args[1:], " "))
			for _, r := range name {
				if !(r == ' ' || strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789", r) || r > 127) {
					return usageErr(fmt.Errorf("list name %q: only letters, digits and spaces are allowed", name))
				}
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			l, err := resolveList(cmd.Context(), c, args[0])
			if err != nil {
				return err
			}
			_, raw, err := eciGetListItems(cmd.Context(), c, l.ID)
			if err != nil {
				return eciErr(err)
			}
			body, err := withQty(raw, 0, map[string]any{"name": name})
			if err != nil {
				return err
			}
			if !flags.dryRun {
				if _, _, err := c.Put(cmd.Context(), eciAPI+"/update-list", map[string]any{"list": body}); err != nil {
					return eciErr(err)
				}
			}
			return printJSONOrLine(cmd, flags, map[string]any{"list_id": l.ID, "old_name": l.Name, "new_name": name, "dry_run": flags.dryRun},
				fmt.Sprintf("rename %q to %q", l.Name, name))
		},
	}
	return cmd
}

func newListsToCartCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "to-cart [list]",
		Short: "Add every available item of a shopping list to the cart (default list if omitted)",
		Long: "Moves a saved list into the cart for checkout. Items stay on the list.\n" +
			"Use this command to push a named list into the cart. Do NOT use it to re-add your most bought items; use 'usual --to-cart' instead.",
		Example:     "  elcorteingles-supermercado-pp-cli lists to-cart \"Lista de compras\" --dry-run",
		Annotations: map[string]string{"mcp:read-only": "false", "pp:data-source": "live"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if harnessDryRun(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "lists to-cart")
			}
			c, err := eciClient(flags)
			if err != nil {
				return err
			}
			l, err := resolveList(cmd.Context(), c, strings.Join(args, " "))
			if err != nil {
				return err
			}
			items, _, err := eciGetListItems(cmd.Context(), c, l.ID)
			if err != nil {
				return eciErr(err)
			}
			db := ledger(cmd)
			defer closeLedger(db)
			res := writeResult{Action: "list to cart", DryRun: flags.dryRun, Results: make([]matchResult, 0, len(items))}
			for _, it := range items {
				m := matchResult{Line: it.Name, Query: it.SalesRef, Candidates: []matchCandidate{}}
				if !it.Available || it.OutOfStck {
					m.Status = "unavailable"
					res.Results = append(res.Results, m)
					res.Skipped++
					continue
				}
				p, ferr := findProduct(cmd.Context(), c, db, it.SalesRef, it.Name)
				if ferr != nil {
					m.Status = "unmatched"
					res.Errors = append(res.Errors, ferr.Error())
					res.Results = append(res.Results, m)
					res.Skipped++
					continue
				}
				q := it.Qty
				if q <= 0 {
					q = 1
				}
				m.Status, m.Best, m.Line = "matched", &p, p.Description
				m.Qty, m.QtyNote = snapQty(q, p) // list quantities are already cart steps
				m.Outcome = "would add"
				if !flags.dryRun {
					if err := eciAddToCart(cmd.Context(), c, p, m.Qty); err != nil {
						m.Outcome, m.Error = "failed", err.Error()
						res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", p.Description, err))
						res.Skipped++
						res.Results = append(res.Results, m)
						continue
					}
					m.Outcome = "added"
					recordEvent(db, p, m.Qty, "cart")
					res.Written++
				}
				res.Results = append(res.Results, m)
			}
			return finishWrite(cmd, flags, res)
		},
	}
	return cmd
}
