package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/mvanhorn/printing-press-library/library/commerce/amazon-orders/internal/client"
	"github.com/mvanhorn/printing-press-library/library/commerce/amazon-orders/internal/parser"
)

const maxOrderDetailHydrationWorkers = 3

type orderDetailGetter interface {
	Get(path string, params map[string]string) (json.RawMessage, error)
}

func fetchOrderDetailHTML(getter orderDetailGetter, orderID string) (json.RawMessage, error) {
	params := map[string]string{"orderID": orderID}
	if c, ok := getter.(*client.Client); ok {
		return authenticatedGet(c, "/your-orders/order-details", params)
	}
	return getter.Get("/your-orders/order-details", params)
}

// parseAndHydrateOrderListPage parses a /your-orders/orders HTML page.
//
// When Amazon serves server-rendered .order-card HTML, it returns the parsed
// summaries directly with zero extra HTTP requests. When /your-orders/orders
// returns client-rendered placeholder cards (either all cards or mixed with
// server-rendered cards), it hydrates the missing placeholder slots up to limit
// via the existing /your-orders/order-details?orderID=<ID> HTML endpoint using
// bounded concurrency and merges all cards back in original page order.
//
// Any hydration error (including partial failure on a page) returns a non-nil
// error so callers such as sync never advance checkpoints past missing orders.
func parseAndHydrateOrderListPage(ctx context.Context, getter orderDetailGetter, raw []byte, limit int) (*parser.OrderListPage, error) {
	page, err := parser.ParseOrderList(raw)
	if err != nil {
		return nil, err
	}

	renderedByID := make(map[string]parser.OrderSummary, len(page.Orders))
	for _, o := range page.Orders {
		if o.OrderID != "" {
			renderedByID[o.OrderID] = o
		}
	}

	// Build the ordered list of card IDs on this page (preserving mixed-page order).
	slotIDs := page.CardOrder
	if len(slotIDs) == 0 {
		slotIDs = make([]string, 0, len(page.Orders)+len(page.PlaceholderOrderIDs))
		for _, o := range page.Orders {
			if o.OrderID != "" {
				slotIDs = append(slotIDs, o.OrderID)
			}
		}
		slotIDs = append(slotIDs, page.PlaceholderOrderIDs...)
	}

	// Apply --limit before deciding which placeholders to hydrate so we never
	// over-fetch detail pages beyond the requested limit.
	if limit > 0 && len(slotIDs) > limit {
		slotIDs = slotIDs[:limit]
	}

	// Collect only the placeholder IDs within the active slot window.
	var toHydrate []string
	for _, id := range slotIDs {
		if _, ok := renderedByID[id]; !ok {
			toHydrate = append(toHydrate, id)
		}
	}

	if len(toHydrate) == 0 || getter == nil {
		orders := make([]parser.OrderSummary, 0, len(slotIDs))
		for _, id := range slotIDs {
			if o, ok := renderedByID[id]; ok {
				orders = append(orders, o)
			}
		}
		page.Orders = orders
		return page, nil
	}

	if ctx == nil {
		ctx = context.Background()
	}
	hctx, cancel := context.WithCancel(ctx)
	defer cancel()

	type hydrationJob struct {
		idx int
		id  string
	}
	jobs := make(chan hydrationJob, len(toHydrate))
	for i, id := range toHydrate {
		jobs <- hydrationJob{idx: i, id: id}
	}
	close(jobs)

	hydrated := make([]*parser.OrderSummary, len(toHydrate))
	slotErrs := make([]error, len(toHydrate))

	var authMu sync.Mutex
	var authFailure error
	setAuthFailure := func(err error) {
		authMu.Lock()
		if authFailure == nil {
			authFailure = err
		}
		authMu.Unlock()
		cancel()
	}

	workers := maxOrderDetailHydrationWorkers
	if len(toHydrate) < workers {
		workers = len(toHydrate)
	}

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if hctx.Err() != nil {
					return
				}
				detailRaw, ferr := fetchOrderDetailHTML(getter, job.id)
				if ferr != nil {
					slotErrs[job.idx] = fmt.Errorf("fetching order %s: %w", job.id, ferr)
					continue
				}
				if ierr := parser.AuthInterstitialError(detailRaw); ierr != nil {
					setAuthFailure(authErr(ierr))
					return
				}
				detail, perr := parser.ParseOrderDetail(detailRaw)
				if perr != nil {
					slotErrs[job.idx] = fmt.Errorf("parsing order %s: %w", job.id, perr)
					continue
				}
				if detail.OrderID == "" {
					detail.OrderID = job.id
				} else if detail.OrderID != job.id {
					slotErrs[job.idx] = fmt.Errorf("order detail page returned %s for requested order %s", detail.OrderID, job.id)
					continue
				}
				summary := detail.ToOrderSummary()
				hydrated[job.idx] = &summary
			}
		}()
	}
	wg.Wait()

	if authFailure != nil {
		return nil, authFailure
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	var firstErr error
	failedCount := 0
	hydratedByID := make(map[string]parser.OrderSummary, len(toHydrate))
	for i, id := range toHydrate {
		if hydrated[i] != nil {
			hydratedByID[id] = *hydrated[i]
			continue
		}
		failedCount++
		if firstErr == nil {
			if slotErrs[i] != nil {
				firstErr = slotErrs[i]
			} else {
				firstErr = fmt.Errorf("failed to hydrate order %s", id)
			}
		}
	}
	if failedCount > 0 {
		return nil, fmt.Errorf("failed to hydrate %d of %d placeholder order(s): %w", failedCount, len(toHydrate), firstErr)
	}

	orders := make([]parser.OrderSummary, 0, len(slotIDs))
	for _, id := range slotIDs {
		if o, ok := renderedByID[id]; ok {
			orders = append(orders, o)
		} else if o, ok := hydratedByID[id]; ok {
			orders = append(orders, o)
		}
	}
	page.Orders = orders
	return page, nil
}
