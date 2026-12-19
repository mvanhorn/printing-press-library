// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-written: platforms without file locking skip cross-process pacing.

//go:build !unix && !windows

package client

import (
	"errors"
	"os"
)

func tryLockPaceFile(*os.File) (bool, error) { return false, errors.New("file locking unsupported") }

func unlockPaceFile(*os.File) error { return nil }
