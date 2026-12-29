// Copyright 2026 Aaron Ky-Riesenbach and contributors. Licensed under Apache-2.0. See LICENSE.
// Novel command scaffold. Implement the RunE body before shipping.
// generate --force preserves implemented bodies; untouched TODO scaffolds may refresh.

// pp:data-source live
// Supported strategies: auto, local, live, or computed. Change this default deliberately.

package cli

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mvanhorn/printing-press-library/library/food-and-dining/mealie/internal/client"

	"github.com/spf13/cobra"
)

var backupName = regexp.MustCompile(`^mealie_(?:[^/\\]*_)?\d{4}(?:\.\d{2}){5}\.zip$`)

type serverBackups struct {
	Imports []struct {
		Name string `json:"name"`
	} `json:"imports"`
}

type backupResult struct {
	File    string   `json:"file"`
	Bytes   int64    `json:"bytes"`
	Entries int      `json:"zip_entries"`
	Pruned  []string `json:"pruned"`
}

func (m *mealie) backupNames() ([]string, error) {
	listed, err := mealieGet[serverBackups](m, "/api/admin/backups", nil)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(listed.Imports))
	for index, item := range listed.Imports {
		names[index] = item.Name
	}
	return names, nil
}

type idleReader struct {
	source io.Reader
	timer  *time.Timer
	idle   time.Duration
}

func (r idleReader) Read(buffer []byte) (int, error) {
	r.timer.Reset(r.idle)
	return r.source.Read(buffer)
}

func (m *mealie) download(token, target string) (int64, error) {
	address := strings.TrimRight(m.client.BaseURL, "/") + "/api/utils/download?token=" + url.QueryEscape(token)
	idle := m.flags.timeout
	if idle <= 0 {
		idle = time.Minute
	}
	ctx, cancel := context.WithCancel(m.cmd.Context())
	defer cancel()
	stalled := time.AfterFunc(idle, cancel)
	defer stalled.Stop()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, fmt.Errorf("building the backup download request failed")
	}
	if m.client.Config != nil {
		for name, value := range m.client.Config.Headers {
			request.Header.Set(name, value)
		}
	}
	downloader := *client.StreamingHTTPClient(m.client.HTTPClient, m.flags.timeout)
	downloader.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := downloader.Do(request)
	if err != nil {
		return 0, apiErr(fmt.Errorf("downloading backup: %w", withoutURL(err)))
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 0, apiErr(fmt.Errorf("downloading backup: HTTP %d", response.StatusCode))
	}
	partial, err := os.CreateTemp(filepath.Dir(target), ".download-*")
	if err != nil {
		return 0, fmt.Errorf("creating download file: %w", err)
	}
	defer os.Remove(partial.Name())
	size, copyErr := io.Copy(partial, idleReader{source: response.Body, timer: stalled, idle: idle})
	if closeErr := partial.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return 0, fmt.Errorf("writing backup: %w", copyErr)
	}
	if _, err := zipEntries(partial.Name()); err != nil {
		return 0, err
	}
	if err := os.Rename(partial.Name(), target); err != nil {
		return 0, fmt.Errorf("saving backup: %w", err)
	}
	return size, nil
}

func withoutURL(err error) error {
	if requestErr, ok := errors.AsType[*url.Error](err); ok {
		return requestErr.Err
	}
	return err
}

func zipEntries(path string) (int, error) {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return 0, apiErr(fmt.Errorf("the download is not a readable zip: %w", err))
	}
	defer archive.Close()
	return len(archive.File), nil
}

func backupStamp(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), ".zip")
	if len(name) > len("2006.01.02.15.04.05") {
		return name[len(name)-len("2006.01.02.15.04.05"):]
	}
	return name
}

func pruneBackups(dir, newest string, keep int) ([]string, error) {
	pruned := []string{}
	if keep <= 0 {
		return pruned, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("listing local backups: %w", err)
	}
	found := []string{}
	for _, entry := range entries {
		if entry.Type().IsRegular() && entry.Name() != newest && backupName.MatchString(entry.Name()) {
			found = append(found, filepath.Join(dir, entry.Name()))
		}
	}
	sort.Slice(found, func(i, j int) bool { return backupStamp(found[i]) > backupStamp(found[j]) })
	if len(found) < keep {
		return pruned, nil
	}
	for _, path := range found[keep-1:] {
		if err := os.Remove(path); err != nil {
			return pruned, fmt.Errorf("pruning %s: %w", path, err)
		}
		pruned = append(pruned, filepath.Base(path))
	}
	return pruned, nil
}

func newNovelBackupCmd(flags *rootFlags) *cobra.Command {
	var output string
	var keep int
	cmd := &cobra.Command{
		Use:         "backup",
		Short:       "Create a server backup, download it and prune old local copies.",
		Long:        "Needs an admin token. --keep limits the copies in the output directory; backups on the server are never deleted.",
		Example:     "  mealie-pp-cli backup --output ./backups --keep 7 --dry-run --json",
		Annotations: map[string]string{"pp:data-source": "live", "mcp:hidden": "true", "pp:live-happy-path": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "backup")
			}
			if output == "" {
				return usageErr(fmt.Errorf("--output is required"))
			}
			if keep < 0 {
				return usageErr(fmt.Errorf("--keep cannot be negative"))
			}
			if err := os.MkdirAll(output, 0o700); err != nil {
				return fmt.Errorf("creating %s: %w", output, err)
			}
			m, cancel, err := newMealie(cmd, flags)
			if err != nil {
				return err
			}
			defer cancel()
			if !cmd.Flags().Changed("timeout") {
				m.client.HTTPClient.Timeout = 15 * time.Minute
			}
			m.client.NoCache = true
			before, err := m.backupNames()
			if err != nil {
				return err
			}
			if _, _, err := m.client.Post(m.cmd.Context(), "/api/admin/backups", struct{}{}); err != nil {
				return m.fail(err)
			}
			after, err := m.backupNames()
			if err != nil {
				return err
			}
			created := slices.DeleteFunc(after, func(name string) bool { return slices.Contains(before, name) })
			if len(created) == 0 {
				return apiErr(fmt.Errorf("the server reported success but no new backup appeared"))
			}
			sort.Strings(created)
			name := created[len(created)-1]
			if !backupName.MatchString(name) {
				return apiErr(fmt.Errorf("the server returned an unexpected backup name %q", name))
			}
			file, err := mealieGet[struct {
				Token string `json:"fileToken"`
			}](m, "/api/admin/backups/"+url.PathEscape(name), nil)
			if err != nil {
				return err
			}
			target := filepath.Join(output, name)
			size, err := m.download(file.Token, target)
			if err != nil {
				return err
			}
			entries, err := zipEntries(target)
			if err != nil {
				return err
			}
			pruned, err := pruneBackups(output, name, keep)
			if err != nil {
				return err
			}
			result := backupResult{File: target, Bytes: size, Entries: entries, Pruned: pruned}
			return emit(cmd, flags, result, func() []string {
				return []string{fmt.Sprintf("Saved %s (%d bytes, %d files); pruned %d old copies", result.File, result.Bytes, result.Entries, len(result.Pruned))}
			})
		},
	}
	cmd.Flags().StringVar(&output, "output", "", "Directory to save the backup in (required)")
	cmd.Flags().IntVar(&keep, "keep", 0, "Keep only this many local backups (0 keeps all)")
	return cmd
}
