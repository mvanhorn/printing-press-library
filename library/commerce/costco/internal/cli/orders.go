package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

// onlineOrdersQuery mirrors the live getOnlineOrders request captured from
// costco.com. warehouseNumber is required by the schema and selects which
// orders come back: see onlineOrdersWarehouse.
const onlineOrdersQuery = `query getOnlineOrders($startDate: String!, $endDate: String!, $pageNumber: Int, $pageSize: Int, $warehouseNumber: String!) {
  getOnlineOrders(startDate: $startDate, endDate: $endDate, pageNumber: $pageNumber, pageSize: $pageSize, warehouseNumber: $warehouseNumber) {
    pageNumber
    pageSize
    totalNumberOfRecords
    bcOrders {
      orderHeaderId
      orderedDate
      sourceOrderNumber
      orderTotal
      warehouseNumber
      status
      emailAddress
      orderLineItems {
        itemId
        itemNumber
        itemDescription
        price
        quantity
        status
        deliveryDate
      }
    }
  }
}`

// onlineOrdersWarehouse is the warehouse number online orders are filed under.
// Asking for an account's home warehouse returns no orders and no error.
const onlineOrdersWarehouse = "847"

// orderMembershipQuery reads the membership an order belongs to; the
// getOnlineOrders type has no such field.
const orderMembershipQuery = `query getOrderDetails($orderNumbers: [String]) {
  getOrderDetails(orderNumbers: $orderNumbers) {
    membershipNumber
  }
}`

// onlineLineItem is one line of an online order. Price is per unit, before any
// order-level discount.
type onlineLineItem struct {
	ItemID          string `json:"itemId"`
	ItemNumber      string `json:"itemNumber"`
	ItemDescription string `json:"itemDescription"`
	Price           num    `json:"price"`
	Quantity        num    `json:"quantity"`
	Status          string `json:"status"`
	DeliveryDate    string `json:"deliveryDate"`
}

type onlineOrder struct {
	OrderHeaderID     string           `json:"orderHeaderId"`
	OrderedDate       string           `json:"orderedDate"`
	SourceOrderNumber string           `json:"sourceOrderNumber"`
	OrderTotal        num              `json:"orderTotal"`
	WarehouseNumber   flexStr          `json:"warehouseNumber"`
	Status            string           `json:"status"`
	OrderLineItems    []onlineLineItem `json:"orderLineItems"`
}

type onlineOrdersPage struct {
	TotalNumberOfRecords int           `json:"totalNumberOfRecords"`
	BCOrders             []onlineOrder `json:"bcOrders"`
}

// onlineOrdersEnvelope decodes getOnlineOrders, which Costco returns as an
// array holding the one requested page.
type onlineOrdersEnvelope struct {
	Data struct {
		GetOnlineOrders []onlineOrdersPage `json:"getOnlineOrders"`
	} `json:"data"`
	Errors []graphQLError `json:"errors"`
}

// orderSummary is the flat row emitted by `orders`.
type orderSummary struct {
	OrderNumber string  `json:"orderNumber"`
	OrderedDate string  `json:"orderedDate"`
	Status      string  `json:"status"`
	ItemCount   int     `json:"itemCount"`
	OrderTotal  float64 `json:"orderTotal"`
}

func fetchOnlineOrdersPage(ctx context.Context, flags *rootFlags, start, end, warehouse string, page, pageSize int) (onlineOrdersPage, error) {
	c, err := flags.newClient()
	if err != nil {
		return onlineOrdersPage{}, err
	}
	body := map[string]any{
		"query": onlineOrdersQuery,
		"variables": map[string]any{
			"startDate":       start,
			"endDate":         end,
			"pageNumber":      page,
			"pageSize":        pageSize,
			"warehouseNumber": warehouse,
		},
	}
	data, _, err := c.PostQueryWithParams(ctx, costcoGraphQLPath, nil, body)
	if err != nil {
		return onlineOrdersPage{}, err
	}
	var env onlineOrdersEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return onlineOrdersPage{}, fmt.Errorf("decoding online orders response: %w", err)
	}
	if len(env.Errors) > 0 {
		return onlineOrdersPage{}, fmt.Errorf("costco API error: %s", env.Errors[0].Message)
	}
	if len(env.Data.GetOnlineOrders) == 0 {
		return onlineOrdersPage{}, fmt.Errorf("costco returned no online orders page")
	}
	return env.Data.GetOnlineOrders[0], nil
}

// fetchOnlineOrders pages through every online order in [start, end]. It stops
// on the reported total, not on a short page: Costco returns at most ten orders
// per page however large pageSize is. maxPages 0 means no limit; truncated
// reports that the limit was reached first.
func fetchOnlineOrders(ctx context.Context, flags *rootFlags, start, end, warehouse string, pageSize, maxPages int) (orders []onlineOrder, truncated bool, err error) {
	for page := 1; maxPages <= 0 || page <= maxPages; page++ {
		p, err := fetchOnlineOrdersPage(ctx, flags, start, end, warehouse, page, pageSize)
		if err != nil {
			return nil, false, err
		}
		orders = append(orders, p.BCOrders...)
		if len(orders) >= p.TotalNumberOfRecords {
			return orders, false, nil
		}
		if len(p.BCOrders) == 0 {
			return nil, false, fmt.Errorf("costco returned %d of %d online orders", len(orders), p.TotalNumberOfRecords)
		}
	}
	return orders, true, nil
}

// fetchOrderMembership returns the membership number one order belongs to.
func fetchOrderMembership(ctx context.Context, flags *rootFlags, orderNumber string) (string, error) {
	c, err := flags.newClient()
	if err != nil {
		return "", err
	}
	body := map[string]any{
		"query":     orderMembershipQuery,
		"variables": map[string]any{"orderNumbers": []string{orderNumber}},
	}
	data, _, err := c.PostQueryWithParams(ctx, costcoGraphQLPath, nil, body)
	if err != nil {
		return "", err
	}
	var env struct {
		Data struct {
			GetOrderDetails struct {
				MembershipNumber flexStr `json:"membershipNumber"`
			} `json:"getOrderDetails"`
		} `json:"data"`
		Errors []graphQLError `json:"errors"`
	}
	if err := json.Unmarshal(data, &env); err != nil {
		return "", fmt.Errorf("decoding order details response: %w", err)
	}
	if len(env.Errors) > 0 {
		return "", fmt.Errorf("costco API error: %s", env.Errors[0].Message)
	}
	membership := env.Data.GetOrderDetails.MembershipNumber.String()
	if membership == "" {
		return "", fmt.Errorf("costco returned no membership number for the newest online order")
	}
	return membership, nil
}

func newOrdersCmd(flags *rootFlags) *cobra.Command {
	var since, until, warehouse string
	var years, pageSize, maxPages int
	cmd := &cobra.Command{
		Use:   "orders",
		Short: "List online costco.com orders for a date range",
		Long: strings.Trim(`
List online costco.com orders (not in-warehouse receipts) for a date range.

Online orders are filed under warehouse number 847, the --warehouse default,
not under your home warehouse. Use 'receipts' for in-warehouse purchases.`, "\n"),
		Example:     "  costco-pp-cli orders --years 2 --json",
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				fmt.Fprintln(cmd.OutOrStdout(), "would fetch online orders for the requested range")
				return nil
			}
			start, end, err := resolveRange(since, until, years)
			if err != nil {
				_ = cmd.Usage()
				return usageErr(err)
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			if pageSize <= 0 {
				pageSize = 10
			}
			if maxPages <= 0 {
				maxPages = 10
			}
			orders, truncated, err := fetchOnlineOrders(ctx, flags, start, end, warehouse, pageSize, maxPages)
			if err != nil {
				return classifyAPIError(err, flags)
			}
			rows := []orderSummary{}
			for _, o := range orders {
				rows = append(rows, orderSummary{
					OrderNumber: o.SourceOrderNumber,
					OrderedDate: o.OrderedDate,
					Status:      o.Status,
					ItemCount:   len(o.OrderLineItems),
					OrderTotal:  o.OrderTotal.float(),
				})
			}
			if truncated && len(rows) > 0 {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: fetched %d pages (%d orders); more may exist — increase --max-pages to fetch all\n", maxPages, len(rows))
			}
			sort.Slice(rows, func(i, j int) bool { return rows[i].OrderedDate > rows[j].OrderedDate })
			b, err := json.Marshal(rows)
			if err != nil {
				return err
			}
			return printOutputWithFlags(cmd.OutOrStdout(), b, flags)
		},
	}
	cmd.Flags().StringVar(&since, "since", "", "Start of range (YYYY-MM-DD or duration)")
	cmd.Flags().StringVar(&until, "until", "", "End of range (YYYY-MM-DD; default today)")
	cmd.Flags().IntVar(&years, "years", 2, "Lookback in years when --since is not set")
	cmd.Flags().StringVar(&warehouse, "warehouse", onlineOrdersWarehouse, "Warehouse number online orders are filed under")
	cmd.Flags().IntVar(&pageSize, "page-size", 10, "Online orders to request per page (Costco returns at most 10)")
	cmd.Flags().IntVar(&maxPages, "max-pages", 10, "Maximum pages to fetch")
	return cmd
}
