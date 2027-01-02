// Copyright 2026 Felix Banuchi and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mvanhorn/printing-press-library/library/health/peloton/internal/cliutil"
)

// errScheduleLockBusy is what tryScheduleLock returns while another process
// holds the lock.
var errScheduleLockBusy = errors.New("another schedule add is running")

var (
	scheduleLockWait = 45 * time.Second
	scheduleLockPath = func() (string, error) {
		dir, err := cliutil.StateDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "schedule-add.lock"), nil
	}
)

// lockScheduleAdds makes adds on this machine take turns. Each MCP call is its
// own process, so a retry sent while the first add is still running would
// otherwise pass the duplicate check before that add lands. The operating system
// drops the lock when its process exits, so a killed add cannot leave it stuck.
func lockScheduleAdds(ctx context.Context) (func(), error) {
	path, err := scheduleLockPath()
	if err != nil {
		return nil, fmt.Errorf("nothing was added; locating the schedule lock: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("nothing was added; creating the schedule lock directory: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, scheduleLockWait)
	defer cancel()
	for {
		release, err := tryScheduleLock(path)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, errScheduleLockBusy) {
			return nil, fmt.Errorf("nothing was added; taking the schedule lock: %w", err)
		}
		select {
		case <-ctx.Done():
			return nil, apiErr(fmt.Errorf("nothing was added: %w. Run schedule list, then try again", errScheduleLockBusy))
		case <-time.After(50 * time.Millisecond):
		}
	}
}
