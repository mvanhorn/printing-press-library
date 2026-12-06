// Copyright 2026 Matt Van Horn and contributors. Licensed under Apache-2.0. See LICENSE.
// Hand-authored local tables for candle history and product snapshots.

package cli

import (
	"context"
	"database/sql"
	"fmt"
)

const candleSchema = `CREATE TABLE IF NOT EXISTS cbx_candles (
	product_id  TEXT    NOT NULL,
	granularity INTEGER NOT NULL,
	time        INTEGER NOT NULL,
	low         REAL    NOT NULL,
	high        REAL    NOT NULL,
	open        REAL    NOT NULL,
	close       REAL    NOT NULL,
	volume      REAL    NOT NULL,
	PRIMARY KEY (product_id, granularity, time)
)`

const snapshotSchema = `CREATE TABLE IF NOT EXISTS cbx_product_snapshots (
	taken_at   TEXT NOT NULL,
	product_id TEXT NOT NULL,
	data       TEXT NOT NULL,
	PRIMARY KEY (taken_at, product_id)
)`

func ensureCandleTable(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, candleSchema); err != nil {
		return fmt.Errorf("creating candle table: %w", err)
	}
	return nil
}

func ensureSnapshotTable(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, snapshotSchema); err != nil {
		return fmt.Errorf("creating snapshot table: %w", err)
	}
	return nil
}

func tableExists(ctx context.Context, db *sql.DB, table string) (bool, error) {
	var name string
	err := db.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking table %s: %w", table, err)
	}
	return true, nil
}

// upsertCandles writes candles in one transaction and returns how many rows
// were new.
func upsertCandles(ctx context.Context, db *sql.DB, rows []candle) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO cbx_candles (product_id, granularity, time, low, high, open, close, volume)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(product_id, granularity, time) DO UPDATE SET
			low=excluded.low, high=excluded.high, open=excluded.open, close=excluded.close, volume=excluded.volume`)
	if err != nil {
		return 0, err
	}
	defer stmt.Close()
	var before int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM cbx_candles WHERE product_id = ? AND granularity = ?`, rows[0].ProductID, rows[0].Granularity).Scan(&before); err != nil {
		return 0, err
	}
	for _, r := range rows {
		if _, err := stmt.ExecContext(ctx, r.ProductID, r.Granularity, r.Time, r.Low, r.High, r.Open, r.Close, r.Volume); err != nil {
			return 0, err
		}
	}
	var after int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM cbx_candles WHERE product_id = ? AND granularity = ?`, rows[0].ProductID, rows[0].Granularity).Scan(&after); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return after - before, nil
}

// maxStoredCandleTime returns the newest stored bucket start, or 0.
func maxStoredCandleTime(ctx context.Context, db *sql.DB, productID string, granularity int) (int64, error) {
	var t sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT MAX(time) FROM cbx_candles WHERE product_id = ? AND granularity = ?`, productID, granularity).Scan(&t)
	if err != nil {
		return 0, err
	}
	return t.Int64, nil
}

// loadCandles returns stored candles in time order within [from, to].
func loadCandles(ctx context.Context, db *sql.DB, productID string, granularity int, from, to int64) ([]candle, error) {
	rows, err := db.QueryContext(ctx, `SELECT time, low, high, open, close, volume FROM cbx_candles
		WHERE product_id = ? AND granularity = ? AND time >= ? AND time <= ? ORDER BY time`, productID, granularity, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]candle, 0)
	for rows.Next() {
		c := candle{ProductID: productID, Granularity: granularity}
		if err := rows.Scan(&c.Time, &c.Low, &c.High, &c.Open, &c.Close, &c.Volume); err != nil {
			_ = rows.Close()
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()
	return out, nil
}

// countGaps counts missing buckets between the first and last stored candle.
func countGaps(times []int64, granularity int) int {
	if len(times) < 2 || granularity <= 0 {
		return 0
	}
	gaps := 0
	for i := 1; i < len(times); i++ {
		d := times[i] - times[i-1]
		if d > int64(granularity) {
			gaps += int(d/int64(granularity)) - 1
		}
	}
	return gaps
}
