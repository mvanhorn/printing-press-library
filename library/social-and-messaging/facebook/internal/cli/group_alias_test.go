// Copyright 2026 fellowship-dev and contributors. Licensed under Apache-2.0.
package cli

import "testing"

func TestGroupInfoCompatibility(t *testing.T) {
	root := RootCmd()
	get, _, err := root.Find([]string{"groups", "get"})
	if err != nil || get.Name() != "get" {
		t.Fatal("missing groups get", err)
	}
	info, _, err := root.Find([]string{"groups", "info"})
	if err != nil || info != get {
		t.Fatal("groups info must resolve to groups get", err)
	}
}
