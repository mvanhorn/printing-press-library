// Copyright 2026 surgeongg and contributors. Licensed under Apache-2.0. See LICENSE.

package config

import (
	"os"
	"strings"
)

// FreeKey is TheSportsDB's public shared key. It is not a secret.
const FreeKey = "123"

// FreeKeyEnvVar names the environment variable that holds a premium key.
const FreeKeyEnvVar = "THESPORTSDB_API_KEY"

// generatedKeyEnvVar is the name the generated loader reads. The generator
// derives it from the URL placeholder and ignores the spec's env name.
const generatedKeyEnvVar = "THESPORTSDB_APIKEY"

// init lets the documented THESPORTSDB_API_KEY work by copying it to the name
// the generated loader reads, unless that name is already set.
func init() {
	if strings.TrimSpace(os.Getenv(generatedKeyEnvVar)) != "" {
		return
	}
	if v := strings.TrimSpace(os.Getenv(FreeKeyEnvVar)); v != "" {
		_ = os.Setenv(generatedKeyEnvVar, v)
	}
}

// PremiumKey returns the premium key in use, or "" when the free key is used.
func (c *Config) PremiumKey() string {
	if c == nil {
		return ""
	}
	k := strings.TrimSpace(c.TemplateVars["apikey"])
	if k == FreeKey {
		return ""
	}
	return k
}
