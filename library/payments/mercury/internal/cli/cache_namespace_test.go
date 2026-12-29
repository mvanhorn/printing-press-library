// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/mvanhorn/printing-press-library/library/payments/mercury/internal/store"
	"github.com/spf13/cobra"
)

func TestCacheNamespaces(t *testing.T) {
	flags := driftTestFlags(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected API request for local read: %s %s", r.Method, r.URL)
		w.WriteHeader(http.StatusBadRequest)
	})
	flags.dataSource = "local"

	db, err := store.OpenWithContext(t.Context(), defaultDBPath("mercury-pp-cli"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for _, fixture := range []struct {
		namespace, id, body string
	}{
		{"recipient-attachments", "tax-form", `{"id":"tax-form"}`},
		{"customers", "customer", `{"id":"customer"}`},
		{"invoice-attachments", "attachments", `{"id":"attachments"}`},
	} {
		if err := db.Upsert(fixture.namespace, fixture.id, json.RawMessage(fixture.body)); err != nil {
			t.Fatal(err)
		}
	}

	for _, test := range []struct {
		command   func(*rootFlags) *cobra.Command
		args      []string
		namespace string
	}{
		{newRecipientsListAttachmentsCmd, []string{"--all"}, "recipient-attachments"},
		{newArListCustomersCmd, []string{"--all"}, "customers"},
		{newArGetCustomerCmd, []string{"customer"}, "customers"},
		{newArGetAttachmentCmd, []string{"attachments"}, "invoice-attachments"},
		{newArListInvoiceAttachmentsCmd, []string{"invoice"}, "invoice-attachments"},
	} {
		cmd := test.command(flags)
		t.Run(cmd.Name(), func(t *testing.T) {
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetErr(io.Discard)
			cmd.SetArgs(test.args)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			var envelope struct{ Meta DataProvenance }
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if envelope.Meta.Source != "local" || envelope.Meta.ResourceType != test.namespace {
				t.Errorf("source = %q and resource type = %q, want local %q", envelope.Meta.Source, envelope.Meta.ResourceType, test.namespace)
			}
		})
	}
}
