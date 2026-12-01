package cli

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/client"
	"github.com/mvanhorn/printing-press-library/library/ai/gemini-notebook/internal/cliutil"
	"github.com/spf13/cobra"
)

const notebookMaxFileBytes = 200 * 1024 * 1024

var notebookFileTypes = map[string]string{
	".pdf":      "application/pdf",
	".docx":     "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".pptx":     "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".odt":      "application/vnd.oasis.opendocument.text",
	".epub":     "application/epub+zip",
	".rtf":      "application/rtf",
	".hwp":      "application/x-hwp",
	".hwpx":     "application/hwp+zip",
	".csv":      "text/csv",
	".txt":      "text/plain",
	".md":       "text/markdown",
	".markdown": "text/markdown",
	".ogg":      "application/x-ogg",
	".3gp":      "video/3gpp",
	".3g2":      "video/3gpp2",
}

type notebookFileInspection struct {
	Filename string `json:"filename"`
	MIMEType string `json:"mimeType"`
	Bytes    int64  `json:"bytes"`
}

func notebookMIMEAllowed(value string) bool {
	if strings.HasPrefix(value, "audio/") || strings.HasPrefix(value, "image/") {
		return true
	}
	if value == "text/rtf" || value == "application/x-hwp-v5" || value == "application/haansofthwp" {
		return true
	}
	for _, known := range notebookFileTypes {
		if known == value {
			return true
		}
	}
	return false
}

func openNotebookFile(path, mediaType string) (*os.File, notebookFileInspection, error) {
	var result notebookFileInspection
	if path == "" {
		return nil, result, usageErr(fmt.Errorf("--file is required"))
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, result, usageErr(fmt.Errorf("inspect --file: %w", err))
	}
	if !info.Mode().IsRegular() {
		return nil, result, usageErr(fmt.Errorf("--file must be a regular file"))
	}
	cleanPath := filepath.Clean(path)
	file, err := os.Open(cleanPath) // #nosec G304 -- user-supplied --file path validated as regular file for local inspection/upload
	if err != nil {
		return nil, result, usageErr(fmt.Errorf("open --file: %w", err))
	}
	inspection, err := inspectNotebookFile(file, mediaType)
	if err != nil {
		_ = file.Close()
		return nil, result, err
	}
	return file, inspection, nil
}

func inspectNotebookFile(file *os.File, mediaType string) (notebookFileInspection, error) {
	var result notebookFileInspection
	info, err := file.Stat()
	if err != nil {
		return result, err
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > notebookMaxFileBytes {
		return result, usageErr(fmt.Errorf("--file must be a non-empty regular file no larger than 200 MiB"))
	}
	if mediaType == "" {
		ext := strings.ToLower(filepath.Ext(file.Name()))
		mediaType = notebookFileTypes[ext]
		if mediaType == "" {
			mediaType = mime.TypeByExtension(ext)
		}
		if mediaType == "" || mediaType == "application/octet-stream" {
			var prefix [512]byte
			n, _ := file.ReadAt(prefix[:], 0)
			mediaType = http.DetectContentType(prefix[:n])
		}
	}
	normalized, _, err := mime.ParseMediaType(mediaType)
	if err != nil || !notebookMIMEAllowed(normalized) {
		return result, usageErr(fmt.Errorf("unsupported MIME type %q; pass a documented --mime-type if detection is incorrect", mediaType))
	}
	return notebookFileInspection{Filename: filepath.Base(file.Name()), MIMEType: normalized, Bytes: info.Size()}, nil
}

// pp:data-source computed
func newNovelSourcesInspectFileCmd(flags *rootFlags) *cobra.Command {
	var path, mediaType string
	cmd := &cobra.Command{
		Use:     "inspect-file",
		Short:   "Check a local file's size and MIME type against upload limits (--file, --mime-type)",
		Example: "  gemini-notebook-pp-cli sources inspect-file --file ./report.pdf --json",
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "computed",
			"mcp:hidden":     "true",
			"pp:happy-args":  "--file=README.md",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources inspect-file")
			}
			file, inspection, err := openNotebookFile(path, mediaType)
			if err != nil {
				return err
			}
			defer file.Close()
			return flags.printJSON(cmd, inspection)
		},
		Args: cobra.NoArgs,
	}
	cmd.Flags().StringVar(&path, "file", "", "Local file to inspect for upload")
	cmd.Flags().StringVar(&mediaType, "mime-type", "", "Override the detected file MIME type")
	return cmd
}

func newNotebookUploadCmd(flags *rootFlags) *cobra.Command {
	var path, mediaType, displayName string
	var resumable bool
	cmd := &cobra.Command{
		Use:     "upload <notebook-id>",
		Short:   "Upload a local file to a notebook via media or resumable transfer (--file, --display-name, --resumable)",
		Example: "  gemini-notebook-pp-cli sources upload 550e8400-e29b-41d4-a716-446655440000 --file ./report.pdf --display-name 'Quarterly report' --dry-run --json",
		Annotations: map[string]string{
			"pp:endpoint":    "sources.upload",
			"pp:method":      "POST",
			"pp:path":        "/upload/v1/notebooks/{notebookId}/sources:upload",
			"pp:happy-args":  "notebook-id=550e8400-e29b-41d4-a716-446655440000;--file=README.md",
			"pp:data-source": "live",
			"mcp:hidden":     "true",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if flags.dryRun && (requiredInputWaived() || len(args) == 0 && path == "") {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources upload")
			}
			if len(args) != 1 {
				return usageErr(fmt.Errorf("pass exactly one notebook ID"))
			}
			id, err := notebookID(args[0])
			if err != nil {
				return err
			}
			if utf8.RuneCountInString(displayName) > 500 {
				return usageErr(fmt.Errorf("--display-name must contain at most 500 characters"))
			}
			if cliutil.IsAnyHarness() && !cliutil.IsVerifyLiveHTTPEnv() {
				return writeDryRun(cmd.OutOrStdout(), flags, "sources upload")
			}
			file, inspection, err := openNotebookFile(path, mediaType)
			if err != nil {
				return dryRunValidationErr(cmd, flags, err)
			}
			defer file.Close()
			if flags.dryRun {
				return flags.printJSON(cmd, map[string]any{
					"dry_run": true, "success": true, "action": "sources upload",
					"notebook": "notebooks/" + id, "file": inspection, "displayName": displayName, "resumable": resumable,
				})
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			response, err := c.UploadNotebookSource(cmd.Context(), client.NotebookUpload{
				Path:        "/upload" + notebookSourcePath(id) + ":upload",
				DisplayName: displayName, MIMEType: inspection.MIMEType, Bytes: inspection.Bytes,
				Content: file, Resumable: resumable,
			})
			if err != nil {
				return classifyAPIError(cmd.OutOrStdout(), err, flags)
			}
			var result struct {
				Source notebookSourceMetadata `json:"source"`
			}
			if err := json.Unmarshal(response, &result); err != nil || result.Source.Name == "" {
				return apiErr(fmt.Errorf("upload response did not identify its source; check the notebook before retrying"))
			}
			return flags.printJSON(cmd, result)
		},
	}
	cmd.Flags().StringVar(&path, "file", "", "Local file to upload to the notebook")
	cmd.Flags().StringVar(&displayName, "display-name", "", "Display name for the new source")
	cmd.Flags().StringVar(&mediaType, "mime-type", "", "Override the detected file MIME type")
	cmd.Flags().BoolVar(&resumable, "resumable", false, "Start an upload session and finalize the transfer")
	return cmd
}
