// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Behavior tests for Tesseract data row storage keying.

package store

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestUpsertBatchWithQuery_CorrectionUpdatesInPlaceWithoutDuplicates(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	query := map[string]string{
		"cube":       "acs_yg_total_population_5",
		"drilldowns": "County,Year",
		"measures":   "Population",
		"include":    "State County:04000US48",
		"time":       "Year.latest",
		"limit":      "100,0",
	}

	first := []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":4780913}`),
	}
	if stored, failed, err := s.UpsertBatchWithQuery("data", query, first); err != nil || stored != 1 || failed != 0 {
		t.Fatalf("first upsert = (%d,%d,%v), want (1,0,nil)", stored, failed, err)
	}

	// Simulate Data USA correcting the population value and being queried with
	// a different page size, sort order, and sync defaults.
	queryLater := map[string]string{
		"cube":       "acs_yg_total_population_5",
		"drilldowns": "Year,County",
		"measures":   "Population",
		"include":    "State County:04000US48",
		"time":       "Year.latest",
		"limit":      "10,0",
		"sort":       "Population.desc",
		"sparse":     "true",
		"filters":    "[]",
	}
	revised := []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":4800000}`),
	}
	if stored, failed, err := s.UpsertBatchWithQuery("data", queryLater, revised); err != nil || stored != 1 || failed != 0 {
		t.Fatalf("revised upsert = (%d,%d,%v), want (1,0,nil)", stored, failed, err)
	}

	count, err := s.Count("data")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("stored data rows = %d, want 1 (revision must update existing row, not duplicate)", count)
	}

	rows, err := s.List("data", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("list = (%d, %v), want 1 row", len(rows), err)
	}
	var obj map[string]any
	if err := json.Unmarshal(rows[0], &obj); err != nil {
		t.Fatalf("unmarshal stored row: %v", err)
	}
	if obj["Population"] != float64(4800000) {
		t.Fatalf("stored Population = %v, want 4800000", obj["Population"])
	}
}

func TestUpsertBatchWithQuery_DistinctCubeOrCutStaysSeparate(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	popQuery := map[string]string{
		"cube":       "acs_yg_total_population_5",
		"drilldowns": "County,Year",
		"measures":   "Population",
	}
	housingQuery := map[string]string{
		"cube":       "acs_yg_housing_median_value_5",
		"drilldowns": "County,Year",
		"measures":   "Property Value",
	}
	cutQuery := map[string]string{
		"cube":       "acs_yg_total_population_5",
		"drilldowns": "County,Year",
		"measures":   "Population",
		"include":    "Sex:1",
	}

	if _, _, err := s.UpsertBatchWithQuery("data", popQuery, []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":4780913}`),
	}); err != nil {
		t.Fatalf("pop upsert: %v", err)
	}
	if _, _, err := s.UpsertBatchWithQuery("data", housingQuery, []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Property Value":290000}`),
	}); err != nil {
		t.Fatalf("housing upsert: %v", err)
	}
	if _, _, err := s.UpsertBatchWithQuery("data", cutQuery, []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":2380000}`),
	}); err != nil {
		t.Fatalf("cut upsert: %v", err)
	}

	count, err := s.Count("data")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 3 {
		t.Fatalf("stored data rows = %d, want 3 distinct query rows", count)
	}
}

func TestUpsertBatchWithQuery_NumericDrilldownKeptAndAliasedMeasureExcluded(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	query := map[string]string{
		"cube":       "acs_yg_age_5",
		"drilldowns": "State,Age,Year",
		"measures":   "Population",
		"alias":      "Population:Pop",
	}
	batch1 := []json.RawMessage{
		json.RawMessage(`{"State ID":"04000US48","State":"Texas","Age":25,"Year":2023,"Pop":400000}`),
		json.RawMessage(`{"State ID":"04000US48","State":"Texas","Age":26,"Year":2023,"Pop":410000}`),
	}
	if _, _, err := s.UpsertBatchWithQuery("data", query, batch1); err != nil {
		t.Fatalf("batch1: %v", err)
	}
	// Correct Age=25 Pop value; Age=25 and Age=26 must stay 2 distinct rows, not 3.
	batch2 := []json.RawMessage{
		json.RawMessage(`{"State ID":"04000US48","State":"Texas","Age":25,"Year":2023,"Pop":405000}`),
	}
	if _, _, err := s.UpsertBatchWithQuery("data", query, batch2); err != nil {
		t.Fatalf("batch2: %v", err)
	}

	count, err := s.Count("data")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 2 {
		t.Fatalf("stored data rows = %d, want 2 (Age 25 updated in place, Age 26 preserved)", count)
	}
}

func TestUpsertBatch_DirectDataFallbackExcludesNumericMeasures(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "data.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	if _, _, err := s.UpsertBatch("data", []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":4780913}`),
	}); err != nil {
		t.Fatalf("first: %v", err)
	}
	if _, _, err := s.UpsertBatch("data", []json.RawMessage{
		json.RawMessage(`{"County ID":"05000US48201","County":"Harris County, TX","Year":2023,"Population":4800000}`),
	}); err != nil {
		t.Fatalf("second: %v", err)
	}

	count, err := s.Count("data")
	if err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("direct UpsertBatch data rows = %d, want 1", count)
	}
}
