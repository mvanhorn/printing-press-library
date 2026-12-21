// Copyright 2026 github-actionsbot and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/media-and-entertainment/flow/internal/flowrpc"
)

// A queue file is the local, versioned plan of generations for one project.
// `queue add` writes it, `queue estimate` prices it, `queue handoff` opens
// Flow for it (generation needs a reCAPTCHA token only Flow's own page can
// mint, so this CLI never submits), and `queue collect` attaches the media
// Flow produced back to each item.
const queueFileVersion = 1

// DefaultQueueFile is used when --file is not given.
const DefaultQueueFile = "flow-queue.json"

// Queue item states.
const (
	QueuePending   = "pending"    // planned, not yet handed to Flow
	QueueHandedOff = "handed_off" // handoff opened Flow for it
	QueueProduced  = "produced"   // collect matched media to it
	QueueMissing   = "missing"    // collect found nothing after handoff
)

// QueueFile is the on-disk queue.
type QueueFile struct {
	Version   int         `json:"version"`
	Name      string      `json:"name,omitempty"`
	ProjectID string      `json:"project_id,omitempty"`
	Revision  int         `json:"revision"`
	CreatedAt string      `json:"created_at"`
	UpdatedAt string      `json:"updated_at"`
	Items     []QueueItem `json:"items"`
}

// QueueItem is one planned generation.
type QueueItem struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`  // image or video
	Model       string   `json:"model"` // HTrJv variant key, or a family name/key
	DurationSec int      `json:"duration_s,omitempty"`
	Count       int      `json:"count"` // outputs requested (default 1)
	Prompt      string   `json:"prompt"`
	Status      string   `json:"status"`
	WorkflowIDs []string `json:"workflow_ids"`
	HandedOffAt string   `json:"handed_off_at,omitempty"`
	CollectedAt string   `json:"collected_at,omitempty"`
	Notes       string   `json:"notes,omitempty"`
}

// loadQueueFile reads a queue file; a missing file is an error the caller
// can test with os.IsNotExist. A file that is not a flow queue (no
// "version" and "items" keys) is refused, so a mistyped path never gets
// rewritten as a queue.
func loadQueueFile(path string) (*QueueFile, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the queue path is the operator-chosen --file/positional; contents are validated as a flow queue before use
	if err != nil {
		return nil, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(b, &keys); err != nil {
		return nil, fmt.Errorf("queue file %s is not valid JSON: %w", path, err)
	}
	if _, ok := keys["version"]; !ok {
		return nil, fmt.Errorf("%s is not a flow queue file (no \"version\" key)", path)
	}
	if _, ok := keys["items"]; !ok {
		return nil, fmt.Errorf("%s is not a flow queue file (no \"items\" key)", path)
	}
	var q QueueFile
	if err := json.Unmarshal(b, &q); err != nil {
		return nil, fmt.Errorf("queue file %s is not valid JSON: %w", path, err)
	}
	if q.Version <= 0 {
		return nil, fmt.Errorf("%s is not a flow queue file (version %d)", path, q.Version)
	}
	if q.Version > queueFileVersion {
		return nil, fmt.Errorf("queue file %s has version %d; this CLI reads up to %d", path, q.Version, queueFileVersion)
	}
	if q.ProjectID != "" && !flowrpc.IsUUID(q.ProjectID) {
		return nil, fmt.Errorf("queue file %s has project_id %q, which is not a Flow project id (expected a UUID)", path, q.ProjectID)
	}
	if q.Items == nil {
		q.Items = []QueueItem{}
	}
	for i := range q.Items {
		if q.Items[i].Count <= 0 {
			q.Items[i].Count = 1
		}
		if q.Items[i].Status == "" {
			q.Items[i].Status = QueuePending
		}
		if q.Items[i].WorkflowIDs == nil {
			q.Items[i].WorkflowIDs = []string{}
		}
	}
	return &q, nil
}

// errQueueLocked means another process holds the queue file's lock.
var errQueueLocked = errors.New("queue file is being changed by another flow-pp-cli process; try again when it finishes")

// withQueueLock holds an exclusive lock (<file>.lock, an OS file lock) for
// the whole load -> modify -> save of a queue file, so two commands cannot
// interleave their writes. It does not wait: a held lock is an error.
func withQueueLock(path string, fn func() error) error {
	ran, err := cliutil.TryWithFileLock(path, fn)
	if err != nil {
		return err
	}
	if !ran {
		return fmt.Errorf("%s: %w", path, errQueueLocked)
	}
	return nil
}

// saveQueueFile checks that the file on disk still has the revision q was
// loaded at (a missing file counts as revision 0), bumps the revision and
// writes atomically (temp file, fsync, rename). An existing file keeps its
// permissions; a new one is 0644.
func saveQueueFile(path string, q *QueueFile) error {
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
		cur, err := loadQueueFile(path)
		if err != nil {
			return fmt.Errorf("re-reading %s before saving: %w", path, err)
		}
		if cur.Revision != q.Revision {
			return fmt.Errorf("queue file %s changed on disk (revision %d, loaded at %d); nothing was saved, run the command again", path, cur.Revision, q.Revision)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	} else if q.Revision != 0 {
		return fmt.Errorf("queue file %s disappeared since it was loaded; nothing was saved", path)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if q.CreatedAt == "" {
		q.CreatedAt = now
	}
	q.UpdatedAt = now
	q.Version = queueFileVersion
	if q.Items == nil {
		q.Items = []QueueItem{}
	}
	next := *q
	next.Revision++
	b, err := json.MarshalIndent(&next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, append(b, '\n'), mode); err != nil {
		return err
	}
	q.Revision = next.Revision
	return nil
}

// writeFileAtomic writes data to a temp file beside path, fsyncs it, sets
// mode, and renames it over path.
func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".flow-queue-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return fail(err)
	}
	if err := tmp.Chmod(mode); err != nil {
		return fail(err)
	}
	if err := tmp.Sync(); err != nil {
		return fail(err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
