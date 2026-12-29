// Copyright 2026 Cathryn Lavery and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"fmt"
	"net/http"

	"github.com/mvanhorn/printing-press-library/library/payments/mercury/internal/client"
	"github.com/spf13/cobra"
)

const receiptsPath = "/spend/receipts"
const receiptPath = receiptsPath + "/{receiptId}"

func newReceiptsCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "receipts", Short: "Upload and match receipts"}
	// MCP exposes these commands as shell-out tools because they have no typed endpoints.
	cmd.AddCommand(newReceiptsListCmd(flags), newReceiptsGetCmd(flags), newReceiptsUploadUrlCmd(flags), newReceiptsMatchCmd(flags))
	return cmd
}

func newReceiptsListCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "list", Short: "List receipts"}
	newSpendListCmd(cmd, flags, "receipts", receiptsPath)
	return cmd
}

func newReceiptsGetCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "get <receiptId>", Short: "Get an item from receipts"}
	return newSpendGetCmd(cmd, flags, "receipts", receiptPath, "receiptId")
}

func newReceiptsUploadUrlCmd(flags *rootFlags) *cobra.Command {
	var fileName string
	cmd := &cobra.Command{
		Use:   "upload-url",
		Short: "Request a file upload URL",
		Long:  "PUT the file to the returned upload URL within five minutes, then run receipts match <id>.",
	}
	cmd.Flags().StringVar(&fileName, "file-name", "", "File name, including its extension")
	return newSpendUploadURLCmd(cmd, flags, "receipts", receiptsPath, &fileName)
}

func newReceiptsMatchCmd(flags *rootFlags) *cobra.Command {
	cmd := &cobra.Command{Use: "match <receiptId>", Short: "Start matching an uploaded receipt"}
	return newSpendWriteCmd(cmd, flags, "receipts", http.MethodPost, receiptPath+"/match", nil, "receiptId")
}

func newSpendUploadURLCmd(cmd *cobra.Command, flags *rootFlags, resource, path string, fileName *string) *cobra.Command {
	return newSpendWriteCmd(cmd, flags, resource, http.MethodPost, path, func(cmd *cobra.Command, _ *client.Client, _ string) (any, error) {
		if cmd.Flags().Changed("file-name") {
			return map[string]string{"fileName": *fileName}, nil
		}
		if !flags.dryRun {
			return nil, fmt.Errorf("required flag %q not set", "file-name")
		}
		return map[string]string{}, nil
	})
}
