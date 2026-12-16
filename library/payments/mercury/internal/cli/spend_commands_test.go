// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"
)

func TestReimbursementMCPVisibility(t *testing.T) {
	group := newReimbursementsCmd(&rootFlags{})
	for _, test := range []struct {
		name   string
		hidden bool
	}{
		{"approve", true},
		{"deny", true},
		{"mark-paid", true},
		{"unmark-paid", true},
		{"create", false},
		{"update", false},
		{"cancel", false},
		{"list", false},
		{"get", false},
	} {
		cmd, _, err := group.Find([]string{test.name})
		if err != nil || cmd.Name() != test.name {
			t.Fatalf("reimbursements %s command not found: %v", test.name, err)
		}
		got, present := cmd.Annotations["mcp:hidden"]
		if present != test.hidden || (test.hidden && got != "true") {
			t.Errorf("%s mcp:hidden = %q (present: %t), want hidden = %t", test.name, got, present, test.hidden)
		}
		if test.name == "create" || test.name == "update" {
			stdin := cmd.Flags().Lookup("stdin")
			if stdin == nil || stdin.Hidden || !reflect.DeepEqual(stdin.Annotations["mcp:hidden"], []string{"true"}) {
				t.Errorf("%s --stdin should be visible in CLI help and hidden from MCP", test.name)
			}
		}
	}
}

type spendRequest struct {
	method, path, query, body string
	status                    int
	response                  string
}

func TestSpendCommands(t *testing.T) {
	const expense = "/spend/reimbursements/expense%2Fone"
	const receipt = "/spend/receipts/receipt%2Fone"
	const reimbursement = `{"amount":12.5,"currency":"USD","datePaidFor":"2026-12-16","merchantName":"Market","categoryId":"category","notes":"Old note","attachments":[{"id":"file"}],"id":"expense/one"}`
	for _, test := range []struct {
		name, resource, key, stdin, wantError, wantCSV string
		group                                          func(*rootFlags) *cobra.Command
		args                                           []string
		requests                                       []spendRequest
	}{
		{
			name: "reimbursements list", group: newReimbursementsCmd,
			args: []string{"list", "--limit", "2", "--order", "desc", "--start-after", "expense/one"},
			requests: []spendRequest{{method: "GET", path: "/spend/reimbursements", query: "limit=2&order=desc&start_after=expense%2Fone", status: 200,
				response: `{"reimbursements":[{"id":"expense/one","amount":12.5}],"page":{}}`}},
		},
		{
			name: "reimbursements single-page CSV", group: newReimbursementsCmd,
			args: []string{"list", "--csv", "--select", "reimbursements.id"},
			requests: []spendRequest{{method: "GET", path: reimbursementsPath, status: 200,
				response: `{"reimbursements":[{"id":"expense/one","amount":12.5}],"page":{}}`}},
			wantCSV: "id\nexpense/one\n",
		},
		{
			name: "reimbursements all-pages CSV", group: newReimbursementsCmd,
			args: []string{"list", "--csv", "--select", "id", "--all"},
			requests: []spendRequest{
				{method: "GET", path: reimbursementsPath, status: 200, response: `{"reimbursements":[{"id":"one","amount":12.5}],"page":{"nextPage":"one"}}`},
				{method: "GET", path: reimbursementsPath, query: "start_after=one", status: 200, response: `{"reimbursements":[{"id":"two","amount":10}],"page":{}}`},
			},
			wantCSV: "id\none\ntwo\n",
		},
		{
			name: "reimbursements get", group: newReimbursementsCmd, args: []string{"get", "expense/one"},
			requests: []spendRequest{{method: "GET", path: expense, status: 200, response: reimbursement}},
		},
		{
			name: "create", group: newReimbursementsCmd, resource: "reimbursements", key: "create-replay",
			args: []string{"create", "--amount", "12.5", "--currency", "USD", "--date-paid-for", "2026-12-16", "--merchant-name", "Market"},
			requests: []spendRequest{{method: "POST", path: "/spend/reimbursements", status: 200, response: `{"id":"expense/one"}`,
				body: `{"amount":12.5,"currency":"USD","datePaidFor":"2026-12-16","merchantName":"Market"}`}},
		},
		{
			name: "update", group: newReimbursementsCmd, resource: "reimbursements",
			args: []string{"update", "expense/one", "--notes", "New note"},
			requests: []spendRequest{
				{method: "GET", path: expense, status: 200, response: reimbursement},
				{method: "PUT", path: expense, status: 200, response: `{"id":"expense/one"}`,
					body: `{"amount":12.5,"currency":"USD","datePaidFor":"2026-12-16","merchantName":"Market","categoryId":"category","notes":"New note"}`},
			},
		},
		{
			name: "update missing reimbursement", group: newReimbursementsCmd, wantError: "HTTP 404",
			args:     []string{"update", "expense/one", "--notes", "New note"},
			requests: []spendRequest{{method: "GET", path: expense, status: 404}},
		},
		{
			name: "update empty reimbursement", group: newReimbursementsCmd, wantError: "current reimbursement is empty",
			args:     []string{"update", "expense/one", "--notes", "New note"},
			requests: []spendRequest{{method: "GET", path: expense, status: 200, response: `null`}},
		},
		{
			name: "update stdin", group: newReimbursementsCmd, resource: "reimbursements",
			args:  []string{"update", "expense/one", "--stdin"},
			stdin: `{"amount":12.50,"currency":"USD","datePaidFor":"2026-12-16","merchantName":"Market","categoryId":null}`,
			requests: []spendRequest{{method: "PUT", path: expense, status: 200, response: `{"id":"expense/one"}`,
				body: `{"amount":12.50,"currency":"USD","datePaidFor":"2026-12-16","merchantName":"Market","categoryId":null}`}},
		},
		{
			name: "approve empty", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"approve", "expense/one"},
			requests: []spendRequest{{method: "POST", path: expense + "/approve", body: `{}`, status: 204}},
		},
		{
			name: "approve with confirmation", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"approve", "expense/one", "--require-approval"},
			requests: []spendRequest{{method: "POST", path: expense + "/approve", body: `{"requireApproval":true}`, status: 202,
				response: `{"id":"approval","status":"pending","dashboardLink":"https://example.test/approval"}`}},
		},
		{
			name: "deny", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"deny", "expense/one", "--reason", "Duplicate"},
			requests: []spendRequest{{method: "POST", path: expense + "/deny", body: `{"reason":"Duplicate"}`, status: 204}},
		},
		{
			name: "cancel", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"cancel", "expense/one"},
			requests: []spendRequest{{method: "POST", path: expense + "/cancel", status: 204}},
		},
		{
			name: "mark paid", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"mark-paid", "expense/one", "--note", "Paid by check"},
			requests: []spendRequest{{method: "POST", path: expense + "/mark-paid", body: `{"note":"Paid by check"}`, status: 204}},
		},
		{
			name: "mark paid without note", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"mark-paid", "expense/one"},
			requests: []spendRequest{{method: "POST", path: expense + "/mark-paid", body: `{}`, status: 204}},
		},
		{
			name: "unmark paid", group: newReimbursementsCmd, resource: "reimbursements", args: []string{"unmark-paid", "expense/one"},
			requests: []spendRequest{{method: "POST", path: expense + "/unmark-paid", status: 204}},
		},
		{
			name: "receipts list", group: newReceiptsCmd, args: []string{"list", "--start-at", "receipt/one"},
			requests: []spendRequest{{method: "GET", path: "/spend/receipts", query: "start_at=receipt%2Fone", status: 200,
				response: `{"receipts":[{"id":"receipt/one","status":"pending"}],"page":{}}`}},
		},
		{
			name: "receipts get", group: newReceiptsCmd, args: []string{"get", "receipt/one"},
			requests: []spendRequest{{method: "GET", path: receipt, status: 200, response: `{"id":"receipt/one","status":"pending"}`}},
		},
		{
			name: "receipts upload URL", group: newReceiptsCmd, resource: "receipts", key: "receipt-replay",
			args: []string{"upload-url", "--file-name", "receipt.pdf"},
			requests: []spendRequest{{method: "POST", path: "/spend/receipts", body: `{"fileName":"receipt.pdf"}`, status: 200,
				response: `{"id":"receipt/one","upload":"https://example.test/upload"}`}},
		},
		{
			name: "receipts match", group: newReceiptsCmd, resource: "receipts", args: []string{"match", "receipt/one"},
			requests: []spendRequest{{method: "POST", path: receipt + "/match", status: 204}},
		},
		{
			name: "attachments upload URL", group: newTransactionCmd, resource: "attachments", key: "attachment-replay",
			args: []string{"attachments", "upload-url", "--file-name", "bill.pdf"},
			requests: []spendRequest{{method: "POST", path: "/attachments", body: `{"fileName":"bill.pdf"}`, status: 200,
				response: `{"attachmentId":"attachment/one","uploadUrl":"https://example.test/upload"}`}},
		},
		{
			name: "attach", group: newTransactionCmd, resource: "attachments", args: []string{"attachments", "attach", "tx/one", "attachment/one", "--attachment-type", "bill"},
			requests: []spendRequest{{method: "POST", path: "/transaction/tx%2Fone/attachments/attachment%2Fone", body: `{"attachmentType":"bill"}`, status: 200,
				response: `{"attachmentId":"attachment/one","transactionId":"tx/one","attachmentType":"bill"}`}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int32
			requestKey := make(chan string, len(test.requests))
			flags := driftTestFlags(t, func(w http.ResponseWriter, r *http.Request) {
				index := int(calls.Add(1)) - 1
				if index >= len(test.requests) {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				want := test.requests[index]
				if r.Method != want.method || r.URL.EscapedPath() != "/api/v1"+want.path || r.URL.RawQuery != want.query {
					t.Errorf("request = %s %s, want %s /api/v1%s with query %q", r.Method, r.URL, want.method, want.path, want.query)
				}
				key := r.Header.Get("Idempotency-Key")
				switch {
				case want.method == "GET":
					if key != "" {
						t.Errorf("GET sent Idempotency-Key: %q", key)
					}
				case test.key != "":
					if key != test.key {
						t.Errorf("Idempotency-Key = %q, want %q", key, test.key)
					}
				case !strings.HasPrefix(key, "pp-") || len(key) != 35:
					t.Errorf("unexpected generated Idempotency-Key %q", key)
				}
				requestKey <- key
				body, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
				}
				checkSpendJSON(t, body, want.body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(want.status)
				if want.response != "" {
					_, _ = io.WriteString(w, want.response)
				}
			})
			cmd := test.group(flags)
			cmd.PersistentFlags().BoolVar(&flags.csv, "csv", false, "")
			cmd.PersistentFlags().StringVar(&flags.selectFields, "select", "", "")
			if test.stdin != "" {
				cmd.SetIn(strings.NewReader(test.stdin))
			}
			args := test.args
			if test.key != "" {
				args = append(args, "--idempotency-key", test.key)
			}
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(args)
			err := cmd.Execute()
			if got := int(calls.Load()); got != len(test.requests) {
				t.Fatalf("requests = %d, want %d", got, len(test.requests))
			}
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("error = %v, want %q", err, test.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var key string
			for range test.requests {
				key = <-requestKey
			}
			if test.wantCSV != "" {
				if got := out.String(); got != test.wantCSV {
					t.Errorf("CSV = %q, want %q", got, test.wantCSV)
				}
				if got := flags.selectFields; got != test.args[3] {
					t.Errorf("select = %q after rendering, want %q", got, test.args[3])
				}
				return
			}
			want := test.requests[len(test.requests)-1]
			if want.method == "GET" {
				var envelope struct {
					Results json.RawMessage
					Meta    DataProvenance
				}
				if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || envelope.Meta.Source != "live" {
					t.Fatalf("invalid read envelope: %s (%v)", &out, err)
				}
				checkSpendJSON(t, envelope.Results, want.response)
				return
			}
			var envelope struct {
				Action, Resource, Path string
				Status                 int
				Success                bool
				IdempotencyKey         string `json:"idempotency_key"`
				Data                   json.RawMessage
			}
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || !envelope.Success || envelope.Status != want.status ||
				envelope.Action != strings.ToLower(want.method) || envelope.Resource != test.resource || envelope.Path != want.path || envelope.IdempotencyKey != key {
				t.Fatalf("invalid write envelope: %s (%v)", &out, err)
			}
			checkSpendJSON(t, envelope.Data, want.response)
		})
	}
}

func checkSpendJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	if want == "" {
		if len(got) != 0 {
			t.Errorf("body = %s, want empty", got)
		}
		return
	}
	var gotValue, wantValue any
	gotDecoder := json.NewDecoder(bytes.NewReader(got))
	gotDecoder.UseNumber()
	wantDecoder := json.NewDecoder(strings.NewReader(want))
	wantDecoder.UseNumber()
	if err := gotDecoder.Decode(&gotValue); err != nil {
		t.Errorf("decoding %q: %v", got, err)
		return
	}
	if err := wantDecoder.Decode(&wantValue); err != nil {
		t.Errorf("invalid fixture %q: %v", want, err)
		return
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Errorf("body = %s, want %s", got, want)
	}
}

func TestSpendValidation(t *testing.T) {
	for _, test := range []struct {
		name, invalidFlag string
		command           func(*rootFlags) *cobra.Command
		args              []string
	}{
		{"zero amount", "--amount", newReimbursementsCreateCmd, []string{"--amount", "0", "--currency", "USD", "--date-paid-for", "2026-12-16", "--merchant-name", "Market"}},
		{"invalid date", "--date-paid-for", newReimbursementsCreateCmd, []string{"--amount", "12.50", "--currency", "USD", "--date-paid-for", "2026/12/16", "--merchant-name", "Market"}},
		{"invalid attachment type", "--attachment-type", newTransactionAttachmentsAttachCmd, []string{"transaction", "attachment", "--attachment-type", "foo"}},
		{"invalid list order", "--order", newReceiptsListCmd, []string{"--order", "foo"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			flags := driftTestFlags(t, func(_ http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request: %s %s", r.Method, r.URL) })
			cmd := test.command(flags)
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(test.args)
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), test.invalidFlag) {
				t.Fatalf("expected validation error for %s, got %v", test.invalidFlag, err)
			}
		})
	}
}

func TestSpendCreateRetryKeyOnError(t *testing.T) {
	for _, test := range []struct {
		name, key string
	}{
		{name: "generated key"},
		{name: "explicit key", key: "create-replay"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requestKey := make(chan string, 1)
			flags := driftTestFlags(t, func(w http.ResponseWriter, r *http.Request) {
				select {
				case requestKey <- r.Header.Get("Idempotency-Key"):
				default:
					t.Error("unexpected additional request")
				}
				w.WriteHeader(http.StatusInternalServerError)
			})
			cmd := newReimbursementsCreateCmd(flags)
			args := []string{"--amount", "12.5", "--currency", "USD", "--date-paid-for", "2026-12-16", "--merchant-name", "Market"}
			if test.key != "" {
				args = append(args, "--idempotency-key", test.key)
			}
			cmd.SetArgs(args)
			cmd.SetOut(io.Discard)
			var stderr bytes.Buffer
			cmd.SetErr(&stderr)
			if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "HTTP 500") {
				t.Fatalf("error = %v, want HTTP 500", err)
			}
			var key string
			select {
			case key = <-requestKey:
			default:
				t.Fatal("server did not receive the request")
			}
			if test.key != "" {
				if key != test.key || strings.Contains(stderr.String(), "idempotency key:") {
					t.Errorf("Idempotency-Key = %q, want %q with no retry notice, stderr = %q", key, test.key, stderr.String())
				}
				return
			}
			want := "idempotency key: " + key + " (pass --idempotency-key " + key + " to retry safely)\n"
			if !strings.HasPrefix(key, "pp-") || !strings.Contains(stderr.String(), want) {
				t.Errorf("Idempotency-Key = %q, stderr = %q, want generated key and notice %q", key, stderr.String(), want)
			}
		})
	}
}

func TestSpendDryRun(t *testing.T) {
	for _, test := range []struct {
		name    string
		command func(*rootFlags) *cobra.Command
		args    []string
	}{
		{"cancel", newReimbursementsCancelCmd, []string{"expense"}},
		{"update", newReimbursementsUpdateCmd, []string{"expense", "--notes", "New note"}},
		{"create with missing flags", newReimbursementsCreateCmd, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			flags := driftTestFlags(t, func(_ http.ResponseWriter, r *http.Request) {
				t.Errorf("dry run sent a request: %s %s", r.Method, r.URL)
			})
			flags.dryRun = true
			cmd := test.command(flags)
			var out, stderr bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(&stderr)
			cmd.SetArgs(test.args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var envelope struct {
				DryRun         bool `json:"dry_run"`
				Status         int
				Success        bool
				IdempotencyKey string `json:"idempotency_key"`
			}
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || !envelope.DryRun || envelope.Status != 0 || envelope.Success || envelope.IdempotencyKey == "" {
				t.Fatalf("invalid dry-run envelope: %s (%v)", &out, err)
			}
			if strings.Contains(stderr.String(), "idempotency key:") {
				t.Errorf("dry run printed a retry notice: %s", &stderr)
			}
			if test.name == "update" && !strings.Contains(stderr.String(), "Unspecified fields are filled from the current reimbursement on a live run.") {
				t.Errorf("missing update explanation: %s", &stderr)
			}
		})
	}
}
