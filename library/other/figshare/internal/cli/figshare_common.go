// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored shared helpers for the figshare novel commands.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/client"
	"github.com/mvanhorn/printing-press-library/library/other/figshare/internal/cliutil"
)

// fsFile is the public file metadata Figshare returns for an article or version.
type fsFile struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ComputedMD5 string `json:"computed_md5"`
	SuppliedMD5 string `json:"supplied_md5"`
	Mimetype    string `json:"mimetype"`
	DownloadURL string `json:"download_url"`
	IsLinkOnly  bool   `json:"is_link_only"`
}

// MD5 returns the checksum Figshare computed, falling back to the uploader-supplied one.
func (f fsFile) MD5() string {
	if f.ComputedMD5 != "" {
		return f.ComputedMD5
	}
	return f.SuppliedMD5
}

type fsLicense struct {
	Value *int   `json:"value"`
	Name  string `json:"name"`
	URL   string `json:"url"`
}

type fsAuthor struct {
	ID        int64  `json:"id"`
	FullName  string `json:"full_name"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	ORCID     string `json:"orcid_id"`
}

// DisplayName returns the author's display name, falling back to first + last
// when full_name is empty.
func (a fsAuthor) DisplayName() string {
	if full := strings.Join(strings.Fields(a.FullName), " "); full != "" {
		return full
	}
	return strings.Join(strings.Fields(a.FirstName+" "+a.LastName), " ")
}

type fsCategory struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

// fsArticle is the subset of the public article/version detail the novel commands use.
type fsArticle struct {
	ID              int64        `json:"id"`
	Title           string       `json:"title"`
	DOI             string       `json:"doi"`
	ResourceDOI     string       `json:"resource_doi"`
	Description     string       `json:"description"`
	Version         int          `json:"version"`
	DefinedTypeName string       `json:"defined_type_name"`
	PublishedDate   string       `json:"published_date"`
	ModifiedDate    string       `json:"modified_date"`
	FigshareURL     string       `json:"figshare_url"`
	URLPublicHTML   string       `json:"url_public_html"`
	Citation        string       `json:"citation"`
	License         *fsLicense   `json:"license"`
	Authors         []fsAuthor   `json:"authors"`
	Categories      []fsCategory `json:"categories"`
	Tags            []string     `json:"tags"`
	Files           []fsFile     `json:"files"`
	IsEmbargoed     bool         `json:"is_embargoed"`
	EmbargoDate     string       `json:"embargo_date"`
	EmbargoType     string       `json:"embargo_type"`
	IsConfidential  bool         `json:"is_confidential"`
	IsPublic        bool         `json:"is_public"`
}

// LicenseName returns the license name, or "" when Figshare did not return one.
func (a fsArticle) LicenseName() string {
	if a.License == nil {
		return ""
	}
	return a.License.Name
}

// PageURL returns the human figshare.com URL for the article.
func (a fsArticle) PageURL() string {
	if a.FigshareURL != "" {
		return a.FigshareURL
	}
	return a.URLPublicHTML
}

// fsRef is a parsed reference to an article: a numeric ID, a figshare DOI,
// a figshare.com URL, or another DOI that must be looked up.
type fsRef struct {
	Raw       string
	ArticleID int64
	Version   int
	DOI       string
}

var (
	fsDOIPattern    = regexp.MustCompile(`(?i)^10\.6084/m9\.figshare\.(\d+)(?:\.v(\d+))?$`)
	fsPrefixedDOI   = regexp.MustCompile(`(?i)^10\.\d{4,9}/.+$`)
	fsHTMLTag       = regexp.MustCompile(`<[^>]*>`)
	fsCollectionDOI = regexp.MustCompile(`(?i)^10\.\d{4,9}/.+\.c\.\d+(?:\.v\d+)?$`)
	fsDOIVersionNum = regexp.MustCompile(`(?i)\.v(\d+)$`)
)

// parseFigshareRef classifies a user-supplied article reference without network calls.
func parseFigshareRef(raw string) (fsRef, error) {
	s := strings.TrimSpace(raw)
	ref := fsRef{Raw: s}
	if s == "" {
		return ref, fmt.Errorf("empty article reference")
	}
	if id, err := strconv.ParseInt(s, 10, 64); err == nil {
		if id <= 0 {
			return ref, fmt.Errorf("article id must be positive: %q", s)
		}
		ref.ArticleID = id
		return ref, nil
	}
	lower := strings.ToLower(s)
	// Accept www-prefixed resolver URLs by dropping the leading "www." label
	// after the scheme, so one prefix list covers both forms.
	for _, scheme := range []string{"https://", "http://"} {
		if strings.HasPrefix(lower, scheme+"www.") {
			s = scheme + s[len(scheme)+len("www."):]
			lower = strings.ToLower(s)
			break
		}
	}
	for _, prefix := range []string{"https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/", "doi.org/", "dx.doi.org/", "doi:"} {
		if strings.HasPrefix(lower, prefix) {
			s = s[len(prefix):]
			lower = strings.ToLower(s)
			break
		}
	}
	if fsCollectionDOI.MatchString(s) {
		return ref, fmt.Errorf("%q is a collection DOI; use 'manifest collection <id>' or 'collections details <id>'", s)
	}
	if m := fsDOIPattern.FindStringSubmatch(s); m != nil {
		ref.ArticleID, _ = strconv.ParseInt(m[1], 10, 64)
		if m[2] != "" {
			ref.Version, _ = strconv.Atoi(m[2])
		}
		ref.DOI = s
		return ref, nil
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		u, err := url.Parse(s)
		if err == nil && isFigshareHost(u.Hostname()) {
			if id, ver, ok := parseFigshareArticlePath(u.Path); ok {
				ref.ArticleID, ref.Version = id, ver
				return ref, nil
			}
		}
		return ref, fmt.Errorf("unrecognized URL %q: pass an article id, a DOI, or a figshare.com/articles/... URL", s)
	}
	if fsPrefixedDOI.MatchString(s) {
		ref.DOI = s
		return ref, nil
	}
	return ref, fmt.Errorf("unrecognized article reference %q: pass an article id (35232034), a DOI (10.6084/m9.figshare.35232034.v1), or a figshare.com URL", s)
}

// resolveFigshareRef turns a reference into an article ID, looking up non-figshare DOIs.
func resolveFigshareRef(ctx context.Context, c *client.Client, raw string) (fsRef, error) {
	ref, err := parseFigshareRef(raw)
	if err != nil {
		return ref, usageErr(err)
	}
	if ref.ArticleID > 0 {
		return ref, nil
	}
	want := stripDOIVersion(ref.DOI)
	for _, key := range []string{"doi", "resource_doi"} {
		data, err := c.Get(ctx, "/articles", map[string]string{key: ref.DOI, "page_size": "10"})
		if err != nil {
			return ref, classifyAPIErrorOnly(err)
		}
		var hits []fsArticle
		if err := json.Unmarshal(data, &hits); err != nil {
			return ref, fmt.Errorf("parsing DOI lookup for %s: %w", ref.DOI, err)
		}
		// The API returns loose matches (for resource_doi, every figshare item
		// linked to a paper), so keep only records whose own DOI is the input.
		var exact []fsArticle
		for _, h := range hits {
			field := h.DOI
			if key == "resource_doi" {
				field = h.ResourceDOI
			}
			if stripDOIVersion(field) == want {
				exact = append(exact, h)
			}
		}
		switch {
		case len(exact) == 1 || (len(exact) > 1 && key == "doi"):
			ref.ArticleID = exact[0].ID
			// Institutional portals mint versioned DOIs outside 10.6084; honor the .vN suffix.
			if key == "doi" && ref.Version == 0 {
				if m := fsDOIVersionNum.FindStringSubmatch(ref.DOI); m != nil {
					ref.Version, _ = strconv.Atoi(m[1])
				}
			}
			return ref, nil
		case len(exact) > 1:
			ids := make([]string, 0, len(exact))
			for _, h := range exact {
				ids = append(ids, strconv.FormatInt(h.ID, 10))
			}
			return ref, usageErr(fmt.Errorf("DOI %s is linked to %d figshare items (%s); pass one article id", ref.DOI, len(exact), strings.Join(ids, ", ")))
		}
	}
	return ref, notFoundErr(fmt.Errorf("no public figshare article found for DOI %s", ref.DOI))
}

var fsDOIVersionSuffix = regexp.MustCompile(`(?i)\.v\d+$`)

// stripDOIVersion lowercases a DOI and drops a trailing .vN version suffix.
func stripDOIVersion(doi string) string {
	return fsDOIVersionSuffix.ReplaceAllString(strings.ToLower(strings.TrimSpace(doi)), "")
}

func fsArticlePath(id int64, version int) string {
	if version > 0 {
		return fmt.Sprintf("/articles/%d/versions/%d", id, version)
	}
	return fmt.Sprintf("/articles/%d", id)
}

// fetchFigshareArticle loads article (or version) detail.
func fetchFigshareArticle(ctx context.Context, c *client.Client, id int64, version int) (fsArticle, error) {
	var a fsArticle
	data, err := c.Get(ctx, fsArticlePath(id, version), nil)
	if err != nil {
		return a, classifyAPIErrorOnly(err)
	}
	if err := json.Unmarshal(data, &a); err != nil {
		return a, fmt.Errorf("parsing article %d: %w", id, err)
	}
	a.Title = cleanFigshareText(a.Title)
	return a, nil
}

// fsMaxFilePages bounds file-list paging (100 files per page). Hitting it is an
// error, never a silently shortened list.
var fsMaxFilePages = 10000

// fetchFigshareFiles pages through the whole public file list of an article or version.
func fetchFigshareFiles(ctx context.Context, c *client.Client, id int64, version int) ([]fsFile, error) {
	path := fsArticlePath(id, version) + "/files"
	return pageFigshareFiles(id, func(page, pageSize int) ([]fsFile, error) {
		params := map[string]string{"page": strconv.Itoa(page), "page_size": strconv.Itoa(pageSize)}
		data, err := c.Get(ctx, path, params)
		if err != nil {
			return nil, classifyAPIErrorOnly(err)
		}
		var batch []fsFile
		if err := json.Unmarshal(data, &batch); err != nil {
			return nil, fmt.Errorf("parsing files for article %d: %w", id, err)
		}
		return batch, nil
	})
}

// fsFilePageSize is the page size requested from the files endpoints.
const fsFilePageSize = 100

// pageFigshareFiles collects pages until a short page arrives. It never returns
// a silently shortened list: exceeding fsMaxFilePages is an error.
func pageFigshareFiles(id int64, fetch func(page, pageSize int) ([]fsFile, error)) ([]fsFile, error) {
	files := make([]fsFile, 0)
	for page := 1; ; page++ {
		if page > fsMaxFilePages {
			return nil, apiErr(fmt.Errorf("article %d lists more than %d files; refusing to return a truncated file list", id, fsMaxFilePages*fsFilePageSize))
		}
		batch, err := fetch(page, fsFilePageSize)
		if err != nil {
			return nil, err
		}
		files = append(files, batch...)
		if len(batch) < fsFilePageSize {
			return files, nil
		}
	}
}

// fsContainerArticle is a row from a collection or project article listing.
type fsContainerArticle struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	DOI   string `json:"doi"`
}

// listFigshareContainer returns the articles of an article/collection/project target.
// For kind "article" it returns the single article ID. scanned reports how many
// listing pages were read; truncated is true when maxArticles stopped the scan.
func listFigshareContainer(ctx context.Context, c *client.Client, kind string, id int64, maxArticles int) (items []fsContainerArticle, truncated bool, err error) {
	items = make([]fsContainerArticle, 0)
	var path string
	switch kind {
	case "article":
		return append(items, fsContainerArticle{ID: id}), false, nil
	case "collection":
		path = fmt.Sprintf("/collections/%d/articles", id)
	case "project":
		path = fmt.Sprintf("/projects/%d/articles", id)
	default:
		return nil, false, usageErr(fmt.Errorf("unknown target kind %q: use article, collection or project", kind))
	}
	const pageSize = 100
	for page := 1; ; page++ {
		data, gerr := c.Get(ctx, path, map[string]string{"page": strconv.Itoa(page), "page_size": strconv.Itoa(pageSize)})
		if gerr != nil {
			return nil, false, classifyAPIErrorOnly(gerr)
		}
		var batch []fsContainerArticle
		if uerr := json.Unmarshal(data, &batch); uerr != nil {
			return nil, false, fmt.Errorf("parsing %s %d articles: %w", kind, id, uerr)
		}
		for _, it := range batch {
			if len(items) >= maxArticles {
				return items, true, nil
			}
			it.Title = cleanFigshareText(it.Title)
			items = append(items, it)
		}
		if len(batch) < pageSize {
			return items, false, nil
		}
	}
}

// parseTargetArgs reads "<article|collection|project> <id>" or a bare article reference.
func parseTargetArgs(args []string) (kind string, rest string, err error) {
	switch len(args) {
	case 1:
		return "article", args[0], nil
	case 2:
		k := strings.ToLower(strings.TrimSpace(args[0]))
		switch k {
		case "article", "articles":
			return "article", args[1], nil
		case "collection", "collections":
			return "collection", args[1], nil
		case "project", "projects":
			return "project", args[1], nil
		}
		return "", "", fmt.Errorf("unknown target kind %q: use article, collection or project", args[0])
	default:
		return "", "", fmt.Errorf("expected <article|collection|project> <id>")
	}
}

func parsePositiveID(s, label string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s must be a positive numeric id, got %q", label, s)
	}
	return id, nil
}

// cleanFigshareText strips search-highlight HTML (<b>, <i>, <p>) and unescapes entities.
func cleanFigshareText(s string) string {
	s = fsHTMLTag.ReplaceAllString(s, " ")
	s = cliutil.CleanText(s)
	return strings.Join(strings.Fields(s), " ")
}

// termSafe makes a remote string safe to print in a terminal table.
func termSafe(s string) string {
	return cliutil.ScrubTerminal(s)
}

// fsFetchFailure records a per-item fetch error in fan-out commands.
type fsFetchFailure struct {
	ArticleID int64  `json:"article_id"`
	Error     string `json:"error"`
}

// parseFigshareArticlePath extracts the article id (and optional version) from a
// figshare.com /articles/... path. The id is the last long numeric segment; a
// short numeric segment after it is the version. Numeric title slugs earlier in
// the path are ignored.
func parseFigshareArticlePath(p string) (int64, int, bool) {
	segs := make([]string, 0)
	for _, seg := range strings.Split(p, "/") {
		if seg != "" {
			segs = append(segs, seg)
		}
	}
	start := -1
	for i, seg := range segs {
		if seg == "articles" {
			start = i
			break
		}
	}
	if start < 0 || len(segs) < start+2 {
		return 0, 0, false
	}
	rest := segs[start+1:]
	isNum := func(x string) bool {
		_, err := strconv.ParseInt(x, 10, 64)
		return err == nil
	}
	last := len(rest) - 1
	if !isNum(rest[last]) {
		return 0, 0, false
	}
	if last >= 1 && isNum(rest[last-1]) && len(rest[last]) <= 3 && len(rest[last-1]) >= 4 {
		id, _ := strconv.ParseInt(rest[last-1], 10, 64)
		v, _ := strconv.Atoi(rest[last])
		return id, v, id > 0
	}
	if len(rest[last]) < 4 {
		return 0, 0, false
	}
	id, _ := strconv.ParseInt(rest[last], 10, 64)
	return id, 0, id > 0
}

func isFigshareHost(h string) bool {
	h = strings.ToLower(h)
	return h == "figshare.com" || strings.HasSuffix(h, ".figshare.com")
}
