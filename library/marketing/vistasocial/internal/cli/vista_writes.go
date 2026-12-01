package cli

// pp:data-source live
// pp:client-call

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/cliutil"
	"github.com/mvanhorn/printing-press-library/library/marketing/vistasocial/internal/vista"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Typed API2 endpoints share api call's schema, precision and write policy.
// Generated flag definitions remain authoritative; no endpoint is removed.
func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		var walk func(*cobra.Command)
		walk = func(cmd *cobra.Command) {
			for _, child := range cmd.Commands() {
				walk(child)
			}
			if cmd.CommandPath() == root.Name()+" auth set-token" && cmd.RunE != nil {
				run := cmd.RunE
				if cmd.Annotations == nil {
					cmd.Annotations = map[string]string{}
				}
				cmd.Annotations["pp:destructive-at-auth"] = "true"
				cmd.RunE = func(cmd *cobra.Command, args []string) error {
					if dryRunOK(flags) {
						return writeDryRun(cmd.OutOrStdout(), flags, "save REST API token")
					}
					if cliutil.IsAnyHarness() {
						return writeHarnessRefusal(cmd.OutOrStdout(), flags, "save REST API token")
					}
					return run(cmd, args)
				}
			}
			op, known := vista.Lookup(cmd.Annotations["pp:path"])
			if !known || cmd.RunE == nil {
				return
			}
			cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
				if f.Value.Type() == "float64" {
					f.Value = &vistaExactNumberFlag{Value: f.Value}
				}
				if f.Value.Type() == "bool" {
					for _, value := range []string{"true", "false"} {
						cmd.Example = strings.ReplaceAll(cmd.Example, "--"+f.Name+" "+value, "--"+f.Name+"="+value)
					}
				}
			})
			cmd.Annotations["pp:data-source"] = "live"
			if !op.ReadOnly {
				cmd.Annotations["pp:preview-happy-path"] = "true"
			}
			cmd.RunE = func(cmd *cobra.Command, args []string) error {
				stdin, _ := cmd.Flags().GetBool("stdin")
				if dryRunOK(flags) && stdin {
					return writeDryRun(cmd.OutOrStdout(), flags, "preview "+op.OperationID+" without reading stdin")
				}
				if !flags.dryRun && !flags.asJSON && !hasChangedLocalFlags(cmd) && cmd.Annotations["pp:requires-input"] == "true" {
					return cmd.Help()
				}
				input, err := vistaTypedInput(cmd, op.Schema, stdin)
				if err != nil {
					return usageErr(err)
				}
				if dryRunOK(flags) {
					if err := vista.ValidateThumbnailInput(op, input); err != nil {
						return usageErr(err)
					}
					return flags.printJSON(cmd, map[string]any{"dry_run": true, "success": true, "action": "preview " + op.OperationID, "would": "POST " + op.Path, "operation": op.OperationID, "method": "POST", "path": op.Path, "input": input})
				}
				body, err := json.Marshal(input)
				if err != nil {
					return usageErr(err)
				}
				call := newVistaAPICallCmd(flags)
				if err := call.Flags().Set("input", string(body)); err != nil {
					return err
				}
				return call.RunE(cmd, []string{op.OperationID})
			}
		}
		walk(root)
	})
}

// Keep the user's numeric lexeme before pflag rounds it to float64. The
// generated value still validates syntax and keeps its type for MCP schemas.
type vistaExactNumberFlag struct {
	pflag.Value
	raw string
}

func (v *vistaExactNumberFlag) Set(raw string) error {
	if err := v.Value.Set(raw); err != nil {
		return err
	}
	v.raw = raw
	return nil
}
func (v *vistaExactNumberFlag) String() string {
	if v.raw != "" {
		return v.raw
	}
	return v.Value.String()
}

func vistaTypedInput(cmd *cobra.Command, schema map[string]any, stdin bool) (map[string]any, error) {
	if stdin {
		b, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), (4<<20)+1))
		if err != nil {
			return nil, fmt.Errorf("reading --stdin: %w", err)
		}
		if len(b) > 4<<20 {
			return nil, fmt.Errorf("--stdin exceeds 4 MiB")
		}
		return vistaInput(string(b))
	}
	index := map[string]*pflag.Flag{}
	cmd.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) { index[vistaFlagKey(f.Name)] = f })
	var object func(map[string]any, string) (map[string]any, error)
	object = func(s map[string]any, prefix string) (map[string]any, error) {
		result := map[string]any{}
		props, _ := s["properties"].(map[string]any)
		for name, value := range props {
			prop, _ := value.(map[string]any)
			key := prefix + vistaFlagKey(name)
			f := index[key]
			if f == nil {
				if _, ok := prop["properties"]; ok {
					child, err := object(prop, key)
					if err != nil {
						return nil, err
					}
					if len(child) > 0 {
						result[name] = child
					}
				}
				continue
			}
			raw := f.Value.String()
			if !f.Changed && (raw == "" || raw == "false" || raw == "0" || raw == "0.0") {
				continue
			}
			kind, _ := prop["type"].(string)
			items, _ := prop["items"].(map[string]any)
			if f.Value.Type() == "string" && kind == "array" && items["type"] == "string" {
				values, err := cliutil.ParseStringList(raw)
				if err != nil {
					return nil, fmt.Errorf("--%s: %w", f.Name, err)
				}
				result[name] = values
				continue
			}
			if f.Value.Type() == "string" && kind == "string" {
				result[name] = raw
				continue
			}
			if f.Value.Type() == "string" && kind != "array" && kind != "object" && !looksLikeJSONComposite(raw) && vistaSchemaAcceptsString(prop) {
				result[name] = raw
				continue
			}
			if !json.Valid([]byte(raw)) {
				return nil, fmt.Errorf("--%s must contain valid JSON", f.Name)
			}
			dec := json.NewDecoder(strings.NewReader(raw))
			dec.UseNumber()
			var parsed any
			if err := dec.Decode(&parsed); err != nil {
				return nil, fmt.Errorf("--%s: %w", f.Name, err)
			}
			result[name] = parsed
		}
		return result, nil
	}
	return object(schema, "")
}

func vistaSchemaAcceptsString(schema map[string]any) bool {
	if kind, ok := schema["type"].(string); ok {
		return kind == "string"
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if choices, ok := schema[key].([]any); ok {
			for _, choice := range choices {
				if s, ok := choice.(map[string]any); ok && vistaSchemaAcceptsString(s) {
					return true
				}
			}
			return false
		}
	}
	return true
}

func vistaFlagKey(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, value)
}
