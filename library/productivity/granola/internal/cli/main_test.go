// Copyright 2026 Damien Stevens and contributors. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"os"
	"testing"
)

// TestMain gives the whole package a throwaway home. Every command refreshes and
// migrates the store in the home directory first, so a test that runs one without
// setting its own would write to the developer's meetings. Windows reads
// USERPROFILE instead of HOME.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "granola-cli-home-")
	if err != nil {
		panic("cli tests: cannot create a home directory: " + err.Error())
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
