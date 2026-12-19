// Copyright 2026 GargantuaX and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/client"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/ai/yir/internal/config"
)

// yirUploadMediaTypes are the input file types the gateway accepts.
var yirUploadMediaTypes = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".webp": "image/webp",
	".mp4":  "video/mp4",
	".webm": "video/webm",
	".mp3":  "audio/mpeg",
	".wav":  "audio/wav",
}

const yirMaxUploadBytes = 2147483648

type yirUploadPart struct {
	PartNumber int    `json:"part_number"`
	Size       int64  `json:"size"`
	URL        string `json:"url"`
}

type yirFile struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	Name      string `json:"name"`
	MediaType string `json:"media_type"`
	Size      int64  `json:"size"`
	Upload    *struct {
		Type      string          `json:"type"`
		Parts     []yirUploadPart `json:"parts"`
		ExpiresAt int64           `json:"expires_at"`
	} `json:"upload"`
}

func newUploadCmd(flags *rootFlags) *cobra.Command {
	var mediaType string
	var idempotencyKey string
	var maxWait string

	cmd := &cobra.Command{
		Use:   "upload [path]",
		Short: "Upload a local image, video or audio file and print its file_ id",
		Long: strings.TrimSpace(`
Upload one local reference file (jpg, png, webp, mp4, webm, mp3, wav; up to
2 GiB) in a single command: create the multipart upload plan, PUT each part
to its signed URL, complete the file and wait until it is ready. Use the
returned id (file_...) as a reference, first frame or source in --input-json.

The default Idempotency-Key is derived from the file name, type and content,
so rerunning the same upload returns the same file instead of a new one.`),
		Example: strings.Trim(`
  yir-pp-cli upload ./frame.png --agent
  yir-pp-cli upload ./voice.wav --select id,status`, "\n"),
		Annotations: map[string]string{
			"pp:typed-exit-codes": "0,2,4,5",
			"pp:data-source":      "live",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "upload")
			}
			if len(args) < 1 || strings.TrimSpace(args[0]) == "" {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("path is required"))
			}
			limit, err := yirMaxWait(maxWait)
			if err != nil {
				return usageErr(err)
			}
			localPath := args[0]
			info, err := os.Stat(localPath)
			if err != nil {
				return usageErr(fmt.Errorf("reading %s: %w", localPath, err))
			}
			if info.IsDir() || info.Size() < 1 || info.Size() > yirMaxUploadBytes {
				return usageErr(fmt.Errorf("%s must be a regular file between 1 byte and 2 GiB", localPath))
			}
			name := filepath.Base(localPath)
			if mediaType == "" {
				mediaType = yirUploadMediaTypes[strings.ToLower(filepath.Ext(name))]
			}
			if mediaType == "" {
				return usageErr(fmt.Errorf("cannot tell the media type of %s; pass --media-type (image/jpeg, image/png, image/webp, video/mp4, video/webm, audio/mpeg or audio/wav)", name))
			}
			src, err := os.Open(localPath) // #nosec G304 -- reading the file named by the positional path is this command's purpose.
			if err != nil {
				return usageErr(err)
			}
			defer src.Close()
			if idempotencyKey == "" {
				idempotencyKey, err = yirUploadKey(src, name, mediaType, info.Size())
				if err != nil {
					return err
				}
			}
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(cmd.Context(), limit+15*time.Minute)
			defer cancel()
			body := map[string]any{
				"files":       []map[string]any{{"name": name, "media_type": mediaType, "size": info.Size()}},
				"upload_mode": "multipart",
			}
			data, _, err := c.PostWithHeaders(ctx, "/v1/files", body, map[string]string{"Idempotency-Key": idempotencyKey})
			if err != nil {
				return yirSubmitAPIError(cmd.OutOrStdout(), err, flags)
			}
			if cliutil.IsVerifyEnv() {
				// The verifier's mock never returns signed part URLs.
				return printJSONFiltered(cmd.OutOrStdout(), json.RawMessage(data), flags)
			}
			var plan struct {
				Files []yirFile `json:"files"`
			}
			if err := json.Unmarshal(data, &plan); err != nil || len(plan.Files) != 1 {
				return apiErr(fmt.Errorf("unexpected upload plan response"))
			}
			file := plan.Files[0]
			switch file.Status {
			case "ready":
				// A replayed key whose file is already uploaded.
			case "pending_upload":
				if file.Upload != nil && file.Upload.ExpiresAt > 0 && time.Now().Unix() >= file.Upload.ExpiresAt {
					return apiErr(fmt.Errorf("the upload plan for file %s expired before its parts were sent; pass a new --idempotency-key to start over", file.ID))
				}
				if err := yirPutParts(ctx, flags, file, src); err != nil {
					return apiErr(err)
				}
				if _, _, err := c.PostWithHeaders(ctx, "/v1/files/"+url.PathEscape(file.ID)+"/complete", map[string]any{}, nil); err != nil {
					return classifyAPIError(cmd.OutOrStdout(), err, flags)
				}
			case "failed", "expired":
				return apiErr(fmt.Errorf("file %s is %s; pass a new --idempotency-key to upload again", file.ID, file.Status))
			}
			ready, err := yirWaitFileReady(ctx, c, file.ID, limit)
			if err != nil {
				return yirAPIError(cmd.OutOrStdout(), err, flags)
			}
			if wantsHumanTable(cmd.OutOrStdout(), flags) {
				var view yirFile
				_ = json.Unmarshal(ready, &view)
				fmt.Fprintf(cmd.OutOrStdout(), "%s  %s  %s  %d bytes\n", view.ID, view.Status, view.MediaType, view.Size)
				return nil
			}
			return printJSONFiltered(cmd.OutOrStdout(), json.RawMessage(ready), flags)
		},
	}
	cmd.Flags().StringVar(&mediaType, "media-type", "", "Override the media type detected from the file extension")
	cmd.Flags().StringVar(&idempotencyKey, "idempotency-key", "", "Upload plan key; defaults to a hash of name, type and content")
	cmd.Flags().StringVar(&maxWait, "max-wait", "5m", "How long to wait for the file to become ready after upload")
	return cmd
}

// yirUploadKey derives a replay-safe key from the file identity and bytes.
func yirUploadKey(src io.ReadSeeker, name, mediaType string, size int64) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%d\x00", name, mediaType, size)
	if _, err := io.Copy(h, src); err != nil {
		return "", fmt.Errorf("hashing upload: %w", err)
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return "yir-pp-cli-upload-" + hex.EncodeToString(h.Sum(nil))[:40], nil
}

// yirPutParts streams each planned part to its signed URL without the
// gateway key, as the upload plan requires.
func yirPutParts(ctx context.Context, flags *rootFlags, file yirFile, src io.ReaderAt) error {
	if file.Upload == nil || file.Upload.Type != "multipart" || len(file.Upload.Parts) == 0 {
		return errors.New("upload plan has no multipart parts")
	}
	cfg, err := config.Load(flags.configPath)
	if err != nil {
		return configErr(err)
	}
	flags.applyTLSFlags(cfg)
	httpClient, err := client.NewPlainHTTPClient(15*time.Minute, cfg)
	if err != nil {
		return configErr(err)
	}
	var offset int64
	for i, part := range file.Upload.Parts {
		u, err := url.Parse(part.URL)
		if err != nil || u.Scheme != "https" || u.Host == "" || part.PartNumber != i+1 || part.Size < 1 || offset+part.Size > file.Size {
			return errors.New("upload plan is invalid")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPut, part.URL, io.NewSectionReader(src, offset, part.Size))
		if err != nil {
			return errors.New("upload plan is invalid")
		}
		req.ContentLength = part.Size
		req, err = client.PrepareRequest(httpClient, req)
		if err != nil {
			return err
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Transport errors can echo the signed URL; keep it out of output.
			return fmt.Errorf("uploading part %d: transport error", part.PartNumber)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("uploading part %d: HTTP %d", part.PartNumber, resp.StatusCode)
		}
		offset += part.Size
	}
	if offset != file.Size {
		return errors.New("upload plan parts do not add up to the file size")
	}
	return nil
}

// yirWaitFileReady polls the file until metadata analysis finishes.
func yirWaitFileReady(ctx context.Context, c *client.Client, id string, limit time.Duration) (json.RawMessage, error) {
	deadline := time.Now().Add(limit)
	delay := 500 * time.Millisecond
	for {
		data, err := c.GetNoCache(ctx, "/v1/files/"+url.PathEscape(id), nil)
		if err != nil {
			return nil, err
		}
		var f yirFile
		if err := json.Unmarshal(data, &f); err != nil {
			return nil, apiErr(fmt.Errorf("unexpected file response"))
		}
		switch f.Status {
		case "ready":
			return data, nil
		case "failed", "expired":
			return nil, apiErr(fmt.Errorf("file %s is %s after upload", id, f.Status))
		}
		if time.Now().Add(delay).After(deadline) {
			return nil, apiErr(fmt.Errorf("file %s still %s after %s; check it with 'yir-pp-cli files get %s'", id, f.Status, limit, id))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
		if delay < 3*time.Second {
			delay *= 2
		}
	}
}

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		addNovelCommandIfAbsent(root, newUploadCmd(flags))
	})
}
