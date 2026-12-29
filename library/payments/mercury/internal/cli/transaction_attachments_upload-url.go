// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"net/http"

	"github.com/mvanhorn/printing-press-library/library/payments/mercury/internal/client"
	"github.com/spf13/cobra"
)

func newTransactionAttachmentsUploadUrlCmd(flags *rootFlags) *cobra.Command {
	var fileName string
	cmd := &cobra.Command{
		Use:   "upload-url",
		Short: "Request a file upload URL",
		Long:  "PUT the file to uploadUrl within five minutes, then run transaction attachments attach <transactionId> <attachmentId>.",
	}
	cmd.Flags().StringVar(&fileName, "file-name", "", "File name, including its extension")
	return newSpendUploadURLCmd(cmd, flags, "attachments", "/attachments", &fileName)
}

func newTransactionAttachmentsAttachCmd(flags *rootFlags) *cobra.Command {
	var attachmentType string
	cmd := &cobra.Command{Use: "attach <transactionId> <attachmentId>", Short: "Attach an uploaded file to a transaction"}
	cmd.Flags().StringVar(&attachmentType, "attachment-type", "", "Attachment type (receipt, bill, or other)")
	return newSpendWriteCmd(cmd, flags, "attachments", http.MethodPost, "/transaction/{transactionId}/attachments/{attachmentId}", func(cmd *cobra.Command, _ *client.Client, _ string) (any, error) {
		if !cmd.Flags().Changed("attachment-type") {
			if !flags.dryRun {
				return nil, fmt.Errorf("required flag %q not set", "attachment-type")
			}
			return map[string]string{}, nil
		}
		switch attachmentType {
		case "receipt", "bill", "other":
			return map[string]string{"attachmentType": attachmentType}, nil
		default:
			return nil, fmt.Errorf("invalid --attachment-type %q: must be receipt, bill, or other", attachmentType)
		}
	}, "transactionId", "attachmentId")
}
