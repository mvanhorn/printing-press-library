package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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
// returns client-rendered placeholder cards whose text is deferred to browser
// JavaScript, it reads the card wrapper order IDs and falls back to the
// existing /your-orders/order-details?orderID=<ID> HTML endpoint using bounded
// concurrency, preserving exact page order.
func parseAndHydrateOrderListPage(ctx context.Context, getter orderDetailGetter, raw []byte, limit int) (*parser.OrderListPage, error) {
	page, err := parser.ParseOrderList(raw)
	if err != nil {
		return nil, err
	}
	if len(page.Orders) > 0 {
		if limit > 0 && len(page.Orders) > limit {
			page.Orders = page.Orders[:limit]
		}
		return page, nil
	}
	if len(page.PlaceholderOrderIDs) == 0 || getter == nil {
		if page.Orders == nil {
			page.Orders = []parser.OrderSummary{}
		}
		return page, nil
	}

	ids := page.PlaceholderOrderIDs
	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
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
	jobs := make(chan hydrationJob, len(ids))
	for i, id := range ids {
		jobs <- hydrationJob{idx: i, id: id}
	}
	close(jobs)

	slots := make([]*parser.OrderSummary, len(ids))
	slotErrs := make([]error, len(ids))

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
	if len(ids) < workers {
		workers = len(ids)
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
				slots[job.idx] = &summary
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

	orders := make([]parser.OrderSummary, 0, len(ids))
	var firstErr error
	failedCount := 0
	for i, s := range slots {
		if s != nil {
			orders = append(orders, *s)
			continue
		}
		if slotErrs[i] != nil {
			failedCount++
			if firstErr == nil {
				firstErr = slotErrs[i]
			}
		}
	}
	if len(orders) == 0 && firstErr != nil {
		return nil, firstErr
	}
	if failedCount > 0 {
		fmt.Fprintf(os.Stderr, "warning: hydrated %d/%d placeholder orders (%d failed; first error: %v)\n",
			len(orders), len(ids), failedCount, firstErr)
	}
	page.Orders = orders
	return page, nil
}
