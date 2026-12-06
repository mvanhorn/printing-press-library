// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// pp:data-source live

package cli

import (
	"crypto/md5"  // #nosec G501 -- content-hash lookup key: deps.dev indexes artifacts by MD5, not used for security
	"crypto/sha1" // #nosec G505 -- content-hash lookup key: deps.dev indexes npm/Maven artifacts by SHA1, not used for security
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

type identifyMatch struct {
	System     string   `json:"system"`
	Name       string   `json:"name"`
	Version    string   `json:"version"`
	Licenses   []string `json:"licenses"`
	Advisories []string `json:"advisories"`
	Deprecated bool     `json:"deprecated"`
}

type identifyResult struct {
	Target   string          `json:"target"`
	HashType string          `json:"hash_type"`
	Digest   string          `json:"digest_base64"`
	Matches  []identifyMatch `json:"matches"`
	Error    string          `json:"error,omitempty"`
}

func newHasher(kind string) (hash.Hash, string, error) {
	switch strings.ToLower(kind) {
	case "sha256":
		return sha256.New(), "SHA256", nil
	case "sha1":
		return sha1.New(), "SHA1", nil // #nosec G401 -- lookup key for deps.dev hash query, not a security primitive
	case "sha512":
		return sha512.New(), "SHA512", nil
	case "md5":
		return md5.New(), "MD5", nil // #nosec G401 -- lookup key for deps.dev hash query, not a security primitive
	}
	return nil, "", usageErr(fmt.Errorf("--hash must be sha256, sha1, sha512 or md5, got %q", kind))
}

// digestFromLiteral parses "sha1:<hex or base64>" style literals.
func digestFromLiteral(s string) (hashType, b64 string, ok bool, err error) {
	i := strings.Index(s, ":")
	if i <= 0 {
		return "", "", false, nil
	}
	prefix := strings.ToLower(s[:i])
	if _, ht, herr := newHasher(prefix); herr == nil {
		val := s[i+1:]
		if raw, decErr := hex.DecodeString(val); decErr == nil {
			return ht, base64.StdEncoding.EncodeToString(raw), true, nil
		}
		if _, decErr := base64.StdEncoding.DecodeString(val); decErr == nil {
			return ht, val, true, nil
		}
		return "", "", true, usageErr(fmt.Errorf("%q is neither hex nor base64", val))
	}
	return "", "", false, nil
}

func newNovelIdentifyCmd(flags *rootFlags) *cobra.Command {
	var hashKind string
	cmd := &cobra.Command{
		Use:   "identify <digest-or-artifact>...",
		Short: "Hash a local file and find which package versions ship it, with licenses and advisories.",
		Long: "Hash local artifacts (jar, tgz, whl, crate, nupkg, gem) and look them up on deps.dev by content hash. " +
			"Instead of a file you can pass a digest literal such as sha1:5b8a3a77... (hex or base64). " +
			"Hash matching works for npm, Cargo, Maven, NuGet, PyPI and RubyGems artifacts; the default hash is sha256, but npm tarballs are indexed by sha1 and sha512.",
		Example: strings.Trim(`
  deps-dev-pp-cli identify sha1:5b8a3a7765dfe001261dde915589e782f8c94d1e --agent
  deps-dev-pp-cli identify ./log4j-core-2.14.1.jar
  deps-dev-pp-cli identify left-pad-1.3.0.tgz --hash sha1`, "\n"),
		Annotations: map[string]string{
			"mcp:read-only":  "true",
			"pp:data-source": "live",
			"pp:happy-args":  "digest-or-artifact=sha1:5b8a3a7765dfe001261dde915589e782f8c94d1e",
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 && cmd.Flags().NFlag() == 0 {
				return cmd.Help()
			}
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "identify")
			}
			if len(args) == 0 {
				_ = cmd.Usage()
				return usageErr(fmt.Errorf("identify needs at least one file or digest literal"))
			}
			if _, _, err := newHasher(hashKind); err != nil {
				return err
			}
			ctx, cancel := boundCtx(cmd.Context(), flags)
			defer cancel()
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			results := make([]identifyResult, 0, len(args))
			failed := 0
			var lastErr error
			for _, target := range args {
				res := identifyResult{Target: target, Matches: make([]identifyMatch, 0)}
				ht, b64, isLiteral, err := digestFromLiteral(target)
				if err != nil {
					return err
				}
				if !isLiteral {
					h, name, _ := newHasher(hashKind)
					f, err := os.Open(target) // #nosec G304 -- the user names the local artifact to hash; read-only
					if err != nil {
						lastErr = usageErr(fmt.Errorf("reading %s: %w", target, err))
						res.Error = lastErr.Error()
						results = append(results, res)
						failed++
						continue
					}
					_, err = io.Copy(h, f)
					_ = f.Close() // read-only file; io.Copy error above is the meaningful one
					if err != nil {
						lastErr = fmt.Errorf("hashing %s: %w", target, err)
						res.Error = lastErr.Error()
						results = append(results, res)
						failed++
						continue
					}
					ht, b64 = name, base64.StdEncoding.EncodeToString(h.Sum(nil))
				}
				res.HashType, res.Digest = ht, b64
				data, err := c.Get(ctx, "/v3/query", map[string]string{"hash.type": ht, "hash.value": b64})
				if err != nil {
					lastErr = wrapLookupErr("hash "+ht, err)
					res.Error = lastErr.Error()
					results = append(results, res)
					failed++
					continue
				}
				var qr struct {
					Results []struct {
						Version depsVersion `json:"version"`
					} `json:"results"`
				}
				if err := json.Unmarshal(data, &qr); err != nil {
					return fmt.Errorf("decoding query result: %w", err)
				}
				for _, r := range qr.Results {
					v := r.Version
					lic := v.Licenses
					if lic == nil {
						lic = []string{}
					}
					res.Matches = append(res.Matches, identifyMatch{System: strings.ToLower(v.VersionKey.System), Name: v.VersionKey.Name, Version: v.VersionKey.Version,
						Licenses: lic, Advisories: v.advisoryIDs(), Deprecated: v.IsDeprecated})
				}
				results = append(results, res)
			}
			if failed == len(results) && lastErr != nil {
				return lastErr
			}
			if !wantsHumanTable(cmd.OutOrStdout(), flags) {
				return renderIdentifyJSON(cmd.OutOrStdout(), results, flags)
			}
			w := cmd.OutOrStdout()
			for _, r := range results {
				if r.Error != "" {
					fmt.Fprintf(w, "%s: %s\n", sanitizeText(r.Target), sanitizeText(r.Error))
					continue
				}
				fmt.Fprintf(w, "%s (%s %s): %d matches\n", sanitizeText(r.Target), r.HashType, r.Digest, len(r.Matches))
				rows := make([]map[string]any, 0, len(r.Matches))
				for _, m := range r.Matches {
					rows = append(rows, map[string]any{"system": m.System, "package": m.Name + "@" + m.Version, "licenses": strings.Join(m.Licenses, ","), "advisories": len(m.Advisories)})
				}
				if len(rows) > 0 {
					if err := printAutoTable(w, sanitizeRows(rows)); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&hashKind, "hash", "sha256", "Hash function for files: sha256, sha1, sha512 or md5")
	return cmd
}

// identifyKeepFields survive --agent/--compact row compaction so a failed
// lookup never looks like a completed lookup with no matches.
var identifyKeepFields = []string{"error", "target", "matches"}

func renderIdentifyJSON(w io.Writer, results []identifyResult, flags *rootFlags) error {
	return printJSONFilteredKeep(w, results, flags, identifyKeepFields...)
}
