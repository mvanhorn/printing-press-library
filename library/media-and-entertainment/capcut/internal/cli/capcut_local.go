package cli

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/spf13/cobra"
)

//go:embed capcut_catalog.json
var capcutCatalog []byte

const capcutInputLimit = 32 << 20

func init() {
	registerNovelCommand(func(root *cobra.Command, flags *rootFlags) {
		capcutGroup(root, "workflow", "Check CapCut workflow inputs").AddCommand(capcutPreflightCmd(flags))
		capcutGroup(root, "shortlist", "Compile a list of creative references").AddCommand(capcutShortlistCmd(flags))
		capcutGroup(root, "footage", "Prepare source footage for CapCut").AddCommand(capcutFootageCmd(flags))
		capcutGroup(root, "drafts", "Inspect CapCut drafts").AddCommand(capcutDraftReviewCmd(flags))
		capcutGroup(root, "credits", "Inspect CapCut generation quotes").AddCommand(capcutCreditsCompareCmd(flags))
	})
}

// capcutResultPayload accepts files saved with either --json or --agent.
func capcutResultPayload(raw json.RawMessage) json.RawMessage {
	var envelope struct {
		Meta struct {
			Source string `json:"source"`
		} `json:"meta"`
		Results json.RawMessage `json:"results"`
	}
	if json.Unmarshal(raw, &envelope) == nil && envelope.Meta.Source != "" && len(envelope.Results) > 0 {
		return envelope.Results
	}
	return raw
}

func capcutReadJSON(path string, target any) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > capcutInputLimit {
		return fmt.Errorf("%s must be a regular JSON file no larger than %d MiB", path, capcutInputLimit>>20)
	}
	file, err := capcutOpenInput(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err = file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > capcutInputLimit {
		return fmt.Errorf("%s must be a regular JSON file no larger than %d MiB", path, capcutInputLimit>>20)
	}
	raw, err := io.ReadAll(io.LimitReader(file, capcutInputLimit+1))
	if err != nil {
		return err
	}
	if len(raw) > capcutInputLimit {
		return fmt.Errorf("%s grew past the JSON input limit", path)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("read JSON %s: %w", path, err)
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return fmt.Errorf("%s must contain exactly one JSON value", path)
	}
	return nil
}

type capcutCatalogTool struct {
	Name        string         `json:"name"`
	DesktopOnly bool           `json:"desktop_only"`
	Input       map[string]any `json:"inputSchema"`
}

func capcutFindTool(name string) (capcutCatalogTool, error) {
	var catalog struct {
		Tools []capcutCatalogTool `json:"tools"`
	}
	if err := json.Unmarshal(capcutCatalog, &catalog); err != nil {
		return capcutCatalogTool{}, err
	}
	for _, tool := range catalog.Tools {
		if tool.Name == name {
			return tool, nil
		}
	}
	return capcutCatalogTool{}, fmt.Errorf("unknown CapCut tool %q; use tools list", name)
}

func capcutValidateInput(name string, arguments map[string]any) error {
	tool, err := capcutFindTool(name)
	if err != nil {
		return err
	}
	if arguments == nil {
		return errors.New("CapCut arguments must be a JSON object")
	}
	compiler := jsonschema.NewCompiler()
	const schemaURL = "urn:capcut:tool-input"
	if err := compiler.AddResource(schemaURL, tool.Input); err != nil {
		return err
	}
	schema, err := compiler.Compile(schemaURL)
	if err != nil {
		return err
	}
	return schema.Validate(arguments)
}

func capcutLocalAnnotation(happyArgs string) map[string]string {
	return map[string]string{
		"mcp:hidden":     "true",
		"mcp:read-only":  "true",
		"pp:data-source": "local",
		"pp:happy-args":  happyArgs,
	}
}

// pp:data-source local
func capcutPreflightCmd(flags *rootFlags) *cobra.Command {
	var input, toolName string
	cmd := &cobra.Command{
		Use: "preflight", Short: "Check local request arguments against a CapCut tool schema",
		Example:     "  capcut-pp-cli workflow preflight --tool capcut_template_search --input examples/request.json --json",
		Annotations: capcutLocalAnnotation("--tool=capcut_template_search;--input=examples/request.json"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "workflow preflight")
			}
			if len(args) != 0 || input == "" || toolName == "" {
				return usageErr(errors.New("workflow preflight requires --tool and --input"))
			}
			tool, err := capcutFindTool(toolName)
			if err != nil {
				return usageErr(err)
			}
			var arguments map[string]any
			if err := capcutReadJSON(input, &arguments); err != nil {
				return usageErr(err)
			}
			if err := capcutValidateInput(toolName, arguments); err != nil {
				return usageErr(err)
			}
			return flags.printJSON(cmd, map[string]any{
				"tool": tool.Name, "valid": true, "desktop_only": tool.DesktopOnly,
				"authorization": "Live tool calls may require CapCut OAuth; this check uses the published schema.",
			})
		},
	}
	cmd.Flags().StringVar(&toolName, "tool", "", "Name of the CapCut tool whose input schema should be checked")
	cmd.Flags().StringVar(&input, "input", "", "JSON object containing the arguments to validate")
	return cmd
}

type capcutMediaFile struct {
	FileName  string `json:"file_name"`
	SizeBytes int64  `json:"size_bytes"`
	Kind      string `json:"media_type"`
}

func capcutFileKind(extension string) string {
	switch strings.ToLower(extension) {
	case ".mp4", ".mov", ".m4v", ".mkv", ".webm", ".avi", ".mpeg", ".mpg", ".3gp", ".ts", ".mts", ".m2ts":
		return "video"
	case ".mp3", ".wav", ".m4a", ".aac", ".flac", ".ogg", ".opus", ".wma", ".aiff", ".aif":
		return "audio"
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".heic", ".heif", ".tif", ".tiff":
		return "image"
	default:
		return ""
	}
}

// pp:data-source local
func capcutFootageCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use: "manifest [files...]", Short: "List source file sizes, names and media types in input order",
		Example:     "  capcut-pp-cli footage manifest examples/intro.mp4 examples/detail.mp4 --json",
		Annotations: capcutLocalAnnotation("<file>=examples/intro.mp4;<file>=examples/detail.mp4"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "footage manifest")
			}
			if len(args) == 0 {
				return usageErr(errors.New("footage manifest requires one or more local files"))
			}
			files := make([]capcutMediaFile, 0, len(args))
			seen := make(map[string]struct{}, len(args))
			for _, path := range args {
				name := filepath.Base(path)
				kind := capcutFileKind(filepath.Ext(name))
				if kind == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 255 {
					return usageErr(fmt.Errorf("unsupported CapCut source name %q", name))
				}
				key := strings.ToLower(name)
				if _, ok := seen[key]; ok {
					return usageErr(fmt.Errorf("duplicate file name %q", name))
				}
				seen[key] = struct{}{}
				info, err := os.Stat(path)
				if err != nil {
					return usageErr(err)
				}
				if !info.Mode().IsRegular() || info.Size() == 0 {
					return usageErr(fmt.Errorf("%s must be a nonempty regular file", path))
				}
				files = append(files, capcutMediaFile{FileName: name, SizeBytes: info.Size(), Kind: kind})
			}
			return flags.printJSON(cmd, map[string]any{"files": files, "count": len(files)})
		},
	}
}

type capcutReference struct {
	Kind  string `json:"type"`
	ID    string `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url,omitempty"`
}

type capcutReferenceItem struct {
	TemplateID  json.RawMessage `json:"template_id"`
	WebID       json.RawMessage `json:"web_id"`
	ResourceID  json.RawMessage `json:"resource_id"`
	Title       string          `json:"title"`
	ShortTitle  string          `json:"short_title"`
	PageURL     string          `json:"page_url"`
	TemplateURL string          `json:"template_url"`
}

func capcutReferenceID(value json.RawMessage) string {
	var id string
	if json.Unmarshal(value, &id) == nil {
		return strings.TrimSpace(id)
	}
	var number json.Number
	if json.Unmarshal(value, &number) == nil {
		return string(number)
	}
	return ""
}

func capcutReferenceURL(values ...string) string {
	for _, value := range values {
		if !utf8.ValidString(value) || strings.ContainsFunc(value, func(char rune) bool {
			return char == '<' || char == '>' || char == '\\' || unicode.IsSpace(char) || unicode.IsControl(char) || unicode.In(char, unicode.Cf)
		}) {
			continue
		}
		link, err := url.Parse(value)
		if err != nil || link.Scheme != "https" || link.User != nil || link.Fragment != "" {
			continue
		}
		host := strings.ToLower(link.Hostname())
		if host != "capcut.com" && !strings.HasSuffix(host, ".capcut.com") {
			continue
		}
		// The vendor's detail links need their exact query. Media preview URLs
		// are never passed to this function.
		query, err := url.ParseQuery(link.RawQuery)
		if err != nil || hasCapCutCredentialQuery(query) {
			continue
		}
		return value
	}
	return ""
}

func capcutMarkdownText(text string) string {
	var escaped strings.Builder
	for _, char := range strings.Join(strings.Fields(text), " ") {
		if unicode.IsControl(char) || unicode.In(char, unicode.Cf) {
			continue
		}
		if strings.ContainsRune(`!"#$%&'()*+,-./:;<=>?@[\]^_`+"`"+`{|}~`, char) {
			escaped.WriteByte('\\')
		}
		escaped.WriteRune(char)
	}
	return escaped.String()
}

func hasCapCutCredentialQuery(query url.Values) bool {
	for key := range query {
		switch strings.ToLower(key) {
		case "access_token", "refresh_token", "id_token", "token", "session_token", "signature", "x-amz-signature":
			return true
		}
	}
	return false
}

// pp:data-source local
func capcutShortlistCmd(flags *rootFlags) *cobra.Command {
	var templatePath, materialPath, format string
	cmd := &cobra.Command{
		Use: "compose", Short: "Compose a deduplicated reference list from selected CapCut results",
		Example: "  capcut-pp-cli shortlist compose --templates examples/templates.json --materials examples/materials.json --json\n" +
			"  capcut-pp-cli shortlist compose --templates examples/templates.json --format markdown",
		Annotations: capcutLocalAnnotation("--templates=examples/templates.json;--materials=examples/materials.json"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if dryRunOK(flags) {
				return writeDryRun(cmd.OutOrStdout(), flags, "shortlist compose")
			}
			if len(args) != 0 || (templatePath == "" && materialPath == "") {
				return usageErr(errors.New("shortlist compose requires --templates or --materials"))
			}
			if format != "json" && format != "markdown" {
				return usageErr(errors.New("--format must be json or markdown"))
			}
			if format == "markdown" && flags.asJSON {
				return usageErr(errors.New("--format markdown cannot be combined with JSON or agent output"))
			}
			references := make([]capcutReference, 0)
			seen := map[string]bool{}
			for _, source := range []struct{ path, kind, key string }{
				{templatePath, "template", "templates"}, {materialPath, "material", "items"},
			} {
				if source.path == "" {
					continue
				}
				var raw json.RawMessage
				if err := capcutReadJSON(source.path, &raw); err != nil {
					return usageErr(err)
				}
				items := bytes.TrimSpace(capcutResultPayload(raw))
				if !bytes.HasPrefix(items, []byte("[")) {
					var payload map[string]json.RawMessage
					if err := json.Unmarshal(items, &payload); err != nil {
						return usageErr(fmt.Errorf("%s: %w", source.path, err))
					}
					var ok bool
					items, ok = payload[source.key]
					if !ok {
						return usageErr(fmt.Errorf("%s has no %s array", source.path, source.key))
					}
				}
				var selected []capcutReferenceItem
				if err := json.Unmarshal(items, &selected); err != nil {
					return usageErr(fmt.Errorf("%s: %w", source.path, err))
				}
				for _, item := range selected {
					id := capcutReferenceID(item.WebID)
					if id == "" {
						id = capcutReferenceID(item.TemplateID)
					}
					if source.kind == "material" {
						id = capcutReferenceID(item.ResourceID)
					}
					if id == "" {
						return usageErr(fmt.Errorf("%s contains a %s without an ID", source.path, source.kind))
					}
					key := source.kind + ":" + id
					if seen[key] {
						continue
					}
					seen[key] = true
					title := strings.TrimSpace(item.Title)
					if title == "" {
						title = item.ShortTitle
					}
					references = append(references, capcutReference{Kind: source.kind, ID: id, Title: title, URL: capcutReferenceURL(item.PageURL, item.TemplateURL)})
				}
			}
			if format == "json" {
				return flags.printJSON(cmd, map[string]any{"items": references, "count": len(references)})
			}
			if _, err := fmt.Fprintln(cmd.OutOrStdout(), "# CapCut references"); err != nil {
				return err
			}
			for _, ref := range references {
				line := fmt.Sprintf("\n- %s %s. %s", ref.Kind, capcutMarkdownText(ref.ID), capcutMarkdownText(ref.Title))
				if ref.URL != "" {
					line += " <" + ref.URL + ">"
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), line); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&templatePath, "templates", "", "JSON results from a completed CapCut template search")
	cmd.Flags().StringVar(&materialPath, "materials", "", "JSON items returned by a CapCut material search")
	cmd.Flags().StringVar(&format, "format", "json", "Output format: json or markdown")
	return cmd
}
