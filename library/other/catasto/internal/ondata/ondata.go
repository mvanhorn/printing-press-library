// Copyright 2026 roberto-bissanti. Licensed under Apache-2.0. See LICENSE.

// Package ondata fetches and queries onData's Parquet release of the Italian
// cadastral map on Source Cooperative. It maps cadastral references
// (comune codice belfiore + foglio + particella) to WGS84 coordinates and
// parcel polygons derived from Agenzia delle Entrate data (CC BY 4.0).
//
// Two Parquet sources:
//   - anagrafica_comuni.parquet: one row per comune, with the URL of its parcel
//     file in the latest release (empty when the source has no file).
//   - <belfiore>_particelle.parquet: one row per mapped parcel of that comune,
//     with a WKB Polygon or MultiPolygon in EPSG:6706 (≈ WGS84), lon first.
package ondata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"
)

// PATCH: Refresh cached ondata files after a day while retaining an offline copy.
const (
	BaseURL         = "https://data.source.coop/ondata/cadastral-italy-geospatial-data"
	Provider        = "ondata/cadastral-italy-geospatial-data"
	IndexFileName   = "anagrafica_comuni.parquet"
	defaultTimeout  = 5 * time.Minute // Rome's file is over 50MB
	defaultCacheTTL = 24 * time.Hour
	parquetSizeHint = 1 << 30  // 1GB upper bound on a parcel file
	indexSizeLimit  = 16 << 20 // index is normally around 550KB
)

// IndexEntry is one row of anagrafica_comuni.parquet.
type IndexEntry struct {
	Comune      string  `parquet:"cod_catastale"`  // codice belfiore (e.g. H501)
	CODISTAT    string  `parquet:"pro_com_t"`      // ISTAT code (zero-padded)
	NomeISTAT   string  `parquet:"comune_istat"`   // e.g. Roma
	NomeCatasto *string `parquet:"nome_catasto"`   // e.g. ROMA
	Rilascio    *int32  `parquet:"rilascio"`       // release date, days since 1970-01-01
	URL         *string `parquet:"url_particelle"` // parcel file in the latest release
	CercaIn     *string `parquet:"cerca_in"`       // comune whose file holds this territory
	Nota        *string `parquet:"nota"`           // why there is no file
}

func (e *IndexEntry) name() string {
	if n := deref(e.NomeCatasto); n != "" {
		return n
	}
	return e.NomeISTAT
}

func (e *IndexEntry) release() string {
	if e.Rilascio == nil {
		return ""
	}
	return time.Unix(int64(*e.Rilascio)*86400, 0).UTC().Format(time.DateOnly)
}

// ParcelRow is one row of a <belfiore>_particelle.parquet file.
type ParcelRow struct {
	parcelKey
	Geometry []byte `parquet:"geometry"`
}

// parcelKey holds the identifying columns, so a lookup can scan them without
// decoding every polygon in the comune.
type parcelKey struct {
	InspireID  string  `parquet:"INSPIREID_LOCALID"`
	Sezione    *string `parquet:"sezione"`
	Foglio     string  `parquet:"foglio"`
	Allegato   *string `parquet:"allegato"`
	Sviluppo   *string `parquet:"sviluppo"`
	Particella string  `parquet:"particella"`
}

// Parcel is one mapped parcel. Lon/Lat is a point inside its geometry.
type Parcel struct {
	InspireID  string    `json:"inspire_id"`
	Sezione    string    `json:"sezione"`
	Foglio     string    `json:"foglio"`
	Allegato   string    `json:"allegato,omitempty"`
	Sviluppo   string    `json:"sviluppo,omitempty"`
	Particella string    `json:"particella"`
	Lon        float64   `json:"lon"`
	Lat        float64   `json:"lat"`
	Geometry   *Geometry `json:"geometry,omitempty"`
}

// ParcelResult holds every parcel matching a reference (at least one). The
// same foglio+particella can repeat within a comune, e.g. across sezioni.
type ParcelResult struct {
	Comune     string
	ComuneName string
	CODISTAT   string
	File       string
	Release    string // release date of the file actually read
	Parcels    []Parcel
}

// ErrNotFound is returned when no matching parcel exists in the dataset.
var ErrNotFound = errors.New("parcel not found")

// ErrComuneNotIndexed is returned when the codice belfiore is not in the index.
var ErrComuneNotIndexed = errors.New("comune not in ondata index")

// ErrComuneNoData is returned when the comune is indexed but the source has no
// parcel file for it, as for almost all of Trentino-Alto Adige.
var ErrComuneNoData = errors.New("no cadastral file for this comune in the ondata dataset")

// PATCH: SourceURL and CacheTTL make refresh policy testable without live requests.
// Client is a small fetch+query helper.
type Client struct {
	HTTP      *http.Client
	CacheDir  string        // local dir to store downloaded Parquet files
	SourceURL string        // dataset base URL; defaults to BaseURL
	CacheTTL  time.Duration // cache freshness; defaults to 24 hours
}

// NewClient returns a client that caches Parquet files under cacheDir.
// If cacheDir is empty, a per-user default is used.
func NewClient(cacheDir string) *Client {
	if cacheDir == "" {
		base, err := os.UserCacheDir()
		if err != nil || base == "" {
			base = os.TempDir()
		}
		cacheDir = filepath.Join(base, "catasto-pp-cli", "ondata")
	}
	// PATCH: Use the same refresh policy for the index and parcel files.
	return &Client{
		HTTP:      &http.Client{Timeout: defaultTimeout},
		CacheDir:  cacheDir,
		SourceURL: BaseURL,
		CacheTTL:  defaultCacheTTL,
	}
}

// LookupIndex returns the index entry for the given comune codice belfiore.
// Codes are case-insensitive; the function uppercases internally.
func (c *Client) LookupIndex(ctx context.Context, comune string) (*IndexEntry, error) {
	comune = strings.ToUpper(strings.TrimSpace(comune))
	path, err := c.fetch(ctx, c.sourceURL()+"/"+IndexFileName, "")
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", IndexFileName, err)
	}
	rows, err := readParquet[IndexEntry](path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", IndexFileName, err)
	}
	for i := range rows {
		if strings.EqualFold(rows[i].Comune, comune) {
			return &rows[i], nil
		}
	}
	return nil, fmt.Errorf("%w: codice belfiore %q", ErrComuneNotIndexed, comune)
}

// LookupParcel resolves a cadastral reference to the matching parcels.
// foglio and particella are matched as strings to preserve zero-padding
// quirks in the source data. An empty sezione matches every sezione.
func (c *Client) LookupParcel(ctx context.Context, comuneCode, sezione, foglio, particella string) (*ParcelResult, error) {
	idx, err := c.LookupIndex(ctx, comuneCode)
	if err != nil {
		return nil, err
	}
	url := deref(idx.URL)
	if url == "" {
		return nil, noDataError(idx)
	}
	// The URL comes from downloaded data: only follow it within the dataset.
	if !strings.HasPrefix(url, c.sourceURL()+"/") {
		return nil, fmt.Errorf("unexpected parcel file URL for %s: %q", idx.Comune, url)
	}
	path, err := c.fetch(ctx, url, idx.release())
	if err != nil {
		return nil, fmt.Errorf("fetch parcels of %s: %w", idx.Comune, err)
	}
	file := filepath.Base(path)
	// Normalize foglio/particella: try exact and zero-padded forms.
	fogliosToTry := normalizeNumericForms(foglio, 4) // ondata foglio is "0002"
	particellasToTry := normalizeNumericForms(particella, 0)
	sezione = strings.TrimSpace(sezione)

	// Row numbers are only valid within one file: keep it open for the whole
	// lookup, since another process may replace the cached copy meanwhile.
	f, pf, err := openParquet(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}
	defer f.Close()
	rows, err := readRows[parcelKey](pf)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}
	// Track diagnostics so a not-found error can distinguish between a wrong
	// foglio, a wrong particella and a wrong sezione, surfacing a few
	// neighboring values so the user can tell whether the input is wrong or
	// the data is incomplete.
	var fogliosMatchedRows int
	var matches []int64
	matchedFoglios := map[string]struct{}{}
	otherSezioni := map[string]struct{}{}
	var nearbyParticelle []string
	for i := range rows {
		r := &rows[i]
		if !anyEqual(r.Foglio, fogliosToTry) {
			matchedFoglios[r.Foglio] = struct{}{}
			continue
		}
		fogliosMatchedRows++
		if !anyEqual(r.Particella, particellasToTry) {
			nearbyParticelle = append(nearbyParticelle, r.Particella)
			continue
		}
		if sezione != "" && !strings.EqualFold(deref(r.Sezione), sezione) {
			otherSezioni[deref(r.Sezione)] = struct{}{}
			continue
		}
		matches = append(matches, int64(i))
	}
	switch {
	case len(matches) > 0:
		parcels, err := readParcels(pf, matches)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", file, err)
		}
		return &ParcelResult{
			Comune:     idx.Comune,
			ComuneName: idx.name(),
			CODISTAT:   idx.CODISTAT,
			File:       file,
			Release:    fileRelease(pf),
			Parcels:    parcels,
		}, nil
	case len(otherSezioni) > 0:
		names := make([]string, 0, len(otherSezioni))
		for s := range otherSezioni {
			if s == "" {
				s = "(none)"
			}
			names = append(names, s)
		}
		sortStringsAsc(names)
		return nil, fmt.Errorf("%w: comune=%s foglio=%s particella=%s is not in sezione=%s; it exists in sezione: %s",
			ErrNotFound, idx.Comune, foglio, particella, sezione, strings.Join(names, ", "))
	case fogliosMatchedRows == 0:
		nearest := nearestFoglio(fogliosToTry[len(fogliosToTry)-1], matchedFoglios)
		hint := ""
		if nearest != "" {
			hint = fmt.Sprintf("; nearest existing foglio is %s", nearest)
		}
		return nil, fmt.Errorf("%w: comune=%s has %d distinct foglios in %s but none match foglio=%s%s",
			ErrNotFound, idx.Comune, len(matchedFoglios), file, foglio, hint)
	default:
		near := closestParticelle(particella, nearbyParticelle, 5)
		return nil, fmt.Errorf("%w: %s", ErrNotFound, missingGeometryMessage(idx.Comune, foglio, particella, fogliosMatchedRows, file, near))
	}
}

func noDataError(idx *IndexEntry) error {
	msg := fmt.Sprintf("%s (%s)", idx.NomeISTAT, idx.Comune)
	if nota := deref(idx.Nota); nota != "" {
		msg += ": " + nota
	}
	if other := deref(idx.CercaIn); other != "" {
		msg += fmt.Sprintf("; retry with --comune %s", other)
	}
	return fmt.Errorf("%w: %s", ErrComuneNoData, msg)
}

// readParcels decodes the geometry of the given rows only.
func readParcels(pf *parquet.File, rows []int64) ([]Parcel, error) {
	reader := parquet.NewGenericReader[ParcelRow](pf)
	defer reader.Close()
	out := make([]Parcel, 0, len(rows))
	for _, n := range rows {
		if err := reader.SeekToRow(n); err != nil {
			return nil, err
		}
		buf := make([]ParcelRow, 1)
		if got, err := reader.Read(buf); got != 1 {
			return nil, fmt.Errorf("read parcel row %d: %w", n, err)
		}
		r := buf[0]
		g, lon, lat, err := decodeGeometry(r.Geometry)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", r.InspireID, err)
		}
		out = append(out, Parcel{
			InspireID:  r.InspireID,
			Sezione:    deref(r.Sezione),
			Foglio:     r.Foglio,
			Allegato:   deref(r.Allegato),
			Sviluppo:   deref(r.Sviluppo),
			Particella: r.Particella,
			Lon:        lon,
			Lat:        lat,
			Geometry:   g,
		})
	}
	return out, nil
}

func missingGeometryMessage(comune, foglio, particella string, parcelCount int, file string, nearest []string) string {
	hint := ""
	if len(nearest) > 0 {
		hint = fmt.Sprintf(" nearest represented particelle: %s.", strings.Join(nearest, ", "))
	}
	// PATCH: Distinguish cadastral existence from geometric representation gaps in ondata/AdE map data.
	return fmt.Sprintf("comune=%s foglio=%s is represented with %d mapped parcels in %s, but particella=%s is not represented in this geometry dataset. The cadastral unit may still exist in Catasto Fabbricati or in official records; this lookup can only return GPS coordinates for parcels present in the mapped ondata/AdE geometry.%s",
		comune, foglio, parcelCount, file, particella, hint)
}

// nearestFoglio returns the foglio key lexicographically closest to target
// from the available set, or "" if the set is empty.
func nearestFoglio(target string, available map[string]struct{}) string {
	if len(available) == 0 {
		return ""
	}
	keys := make([]string, 0, len(available))
	for k := range available {
		keys = append(keys, k)
	}
	sortStringsAsc(keys)
	for _, k := range keys {
		if k >= target {
			return k
		}
	}
	return keys[len(keys)-1]
}

// closestParticelle returns up to maxN particella values lexicographically
// adjacent to target from the provided slice.
func closestParticelle(target string, vals []string, maxN int) []string {
	if len(vals) == 0 || maxN <= 0 {
		return nil
	}
	sortStringsAsc(vals)
	insert := len(vals)
	for i, v := range vals {
		if v >= target {
			insert = i
			break
		}
	}
	lo := insert - maxN/2
	if lo < 0 {
		lo = 0
	}
	hi := lo + maxN
	if hi > len(vals) {
		hi = len(vals)
		lo = hi - maxN
		if lo < 0 {
			lo = 0
		}
	}
	return vals[lo:hi]
}

func sortStringsAsc(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j-1] > s[j]; j-- {
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

// PATCH: Refresh stale cached files atomically and retain a usable offline copy.
// fetch returns the cached copy of a dataset file, refreshing it after its TTL
// or as soon as the index points to a different release. An unchanged file is
// revalidated without downloading it again. A failed refresh keeps an existing
// nonempty copy available for offline lookups.
func (c *Client) fetch(ctx context.Context, url, release string) (string, error) {
	fileName := url[strings.LastIndex(url, "/")+1:]
	if fileName == "" || fileName == "." || fileName == ".." || strings.ContainsAny(fileName, `\?#%`) {
		return "", fmt.Errorf("invalid cadastral dataset filename %q", fileName)
	}
	if err := os.MkdirAll(c.CacheDir, 0o755); err != nil {
		return "", err
	}
	local := filepath.Join(c.CacheDir, fileName)
	fi, statErr := os.Lstat(local)
	hasCache := statErr == nil && fi.Mode().IsRegular() && fi.Size() > 0
	ttl := c.CacheTTL
	if ttl <= 0 {
		ttl = defaultCacheTTL
	}
	sameRelease := hasCache && (release == "" || cachedRelease(local) == release)
	if sameRelease && time.Since(fi.ModTime()) < ttl {
		return local, nil
	}
	useStaleOnFailure := func(err error) (string, error) {
		if hasCache && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "warning: refresh failed for %s; using cached cadastral data\n", fileName)
			return local, nil
		}
		return "", err
	}
	started := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return useStaleOnFailure(err)
	}
	req.Header.Set("User-Agent", "catasto-pp-cli (+https://github.com/mvanhorn/cli-printing-press)")
	if sameRelease {
		// The copy's mtime is when it was last known to be current.
		req.Header.Set("If-Modified-Since", fi.ModTime().UTC().Format(http.TimeFormat))
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return useStaleOnFailure(err)
	}
	defer resp.Body.Close()
	if sameRelease && resp.StatusCode == http.StatusNotModified {
		_ = os.Chtimes(local, started, started)
		return local, nil
	}
	if resp.StatusCode != http.StatusOK {
		return useStaleOnFailure(fmt.Errorf("GET %s: HTTP %d", url, resp.StatusCode))
	}
	limit := int64(parquetSizeHint)
	if fileName == IndexFileName {
		limit = indexSizeLimit
	}
	if resp.ContentLength > limit {
		return useStaleOnFailure(fmt.Errorf("cadastral dataset %s exceeds %d bytes", fileName, limit))
	}
	tmp, err := os.CreateTemp(c.CacheDir, fileName+".part-*")
	if err != nil {
		return useStaleOnFailure(err)
	}
	n, err := io.Copy(tmp, io.LimitReader(resp.Body, limit+1))
	if err != nil || n == 0 || n > limit {
		tmp.Close()
		os.Remove(tmp.Name())
		if err == nil {
			if n == 0 {
				err = fmt.Errorf("empty cadastral dataset %s", fileName)
			} else {
				err = fmt.Errorf("cadastral dataset %s exceeds %d bytes", fileName, limit)
			}
		}
		return useStaleOnFailure(err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return useStaleOnFailure(err)
	}
	if err := validateDownloadedParquet(tmp.Name(), fileName); err != nil {
		os.Remove(tmp.Name())
		return useStaleOnFailure(fmt.Errorf("invalid cadastral dataset %s: %w", fileName, err))
	}
	_ = os.Chtimes(tmp.Name(), started, started)
	if err := os.Rename(tmp.Name(), local); err != nil {
		os.Remove(tmp.Name())
		return useStaleOnFailure(err)
	}
	return local, nil
}

// Validate every row through the same typed decoder used by lookups before a
// downloaded file can replace the offline copy. Read in batches to keep memory
// bounded even when a Parquet file approaches the download limit.
func validateDownloadedParquet(path, fileName string) (err error) {
	// parquet-go can panic while mapping an incompatible downloaded schema
	// onto the typed rows. Treat that as a rejected refresh, preserving the
	// existing offline file instead of terminating the lookup.
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("Parquet decoder rejected incompatible schema: %v", recovered)
		}
	}()
	f, pf, err := openParquet(path)
	if err != nil {
		return err
	}
	defer f.Close()
	textKinds := []parquet.Kind{parquet.ByteArray, parquet.FixedLenByteArray}
	required := map[string][]parquet.Kind{"INSPIREID_LOCALID": textKinds, "foglio": textKinds, "particella": textKinds, "geometry": textKinds}
	if fileName == IndexFileName {
		required = map[string][]parquet.Kind{"cod_catastale": textKinds, "pro_com_t": textKinds, "comune_istat": textKinds, "url_particelle": textKinds, "rilascio": {parquet.Int32}}
	}
	for column, kinds := range required {
		leaf, ok := pf.Schema().Lookup(column)
		if !ok {
			return fmt.Errorf("missing Parquet column %s", column)
		}
		got := leaf.Node.Type().Kind()
		compatible := false
		for _, kind := range kinds {
			if got == kind {
				compatible = true
				break
			}
		}
		if !compatible {
			return fmt.Errorf("Parquet column %s has incompatible type %s", column, got)
		}
	}
	if fileName == IndexFileName {
		return validateParquetRows[IndexEntry](pf, nil)
	}
	return validateParquetRows(pf, func(r *ParcelRow) error {
		if _, _, err := parseGeometry(r.Geometry); err != nil {
			return fmt.Errorf("%s: %w", r.InspireID, err)
		}
		return nil
	})
}

func validateParquetRows[T any](pf *parquet.File, check func(*T) error) error {
	reader := parquet.NewGenericReader[T](pf)
	defer reader.Close()
	rows := make([]T, 1024)
	total := 0
	for {
		n, err := reader.Read(rows)
		total += n
		for i := 0; check != nil && i < n; i++ {
			if err := check(&rows[i]); err != nil {
				return err
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("Parquet reader made no progress")
		}
	}
	if total == 0 {
		return fmt.Errorf("Parquet file has no rows")
	}
	return nil
}

func openParquet(path string) (*os.File, *parquet.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	pf, err := parquet.OpenFile(f, fi.Size())
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, pf, nil
}

// fileRelease returns the release date recorded in a parcel file's metadata,
// or "" when it is missing.
func fileRelease(pf *parquet.File) string {
	release, _ := pf.Lookup("rilascio")
	return release
}

// cachedRelease is fileRelease for a path, or "" when the file is unreadable.
func cachedRelease(path string) string {
	f, pf, err := openParquet(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	return fileRelease(pf)
}

// readParquet reads the columns of T from an entire Parquet file.
func readParquet[T any](path string) ([]T, error) {
	f, pf, err := openParquet(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readRows[T](pf)
}

func readRows[T any](pf *parquet.File) ([]T, error) {
	reader := parquet.NewGenericReader[T](pf)
	defer reader.Close()
	out := make([]T, reader.NumRows())
	n, err := reader.Read(out)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return out[:n], nil
}

func (c *Client) sourceURL() string {
	if c.SourceURL == "" {
		return BaseURL
	}
	return strings.TrimRight(c.SourceURL, "/")
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func normalizeNumericForms(s string, pad int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{s}
	}
	forms := []string{s}
	// Try as integer for stripped leading zeros + padded.
	if n, err := strconv.Atoi(s); err == nil {
		forms = appendUnique(forms, strconv.Itoa(n))
		if pad > 0 {
			forms = appendUnique(forms, fmt.Sprintf("%0*d", pad, n))
		}
	}
	return forms
}

func anyEqual(s string, opts []string) bool {
	for _, o := range opts {
		if strings.EqualFold(s, o) {
			return true
		}
	}
	return false
}

func appendUnique(xs []string, s string) []string {
	for _, x := range xs {
		if x == s {
			return xs
		}
	}
	return append(xs, s)
}
