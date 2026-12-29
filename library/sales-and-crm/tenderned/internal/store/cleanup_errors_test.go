// Copyright 2026 markvandeven and contributors. Licensed under Apache-2.0. See LICENSE.
package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"testing"
)

var errCleanupWrite = errors.New("fixture write failed")
var errCleanupRollback = errors.New("fixture rollback failed")

type cleanupDriver struct{}
type cleanupConn struct{}
type cleanupTx struct{}

func (cleanupDriver) Open(string) (driver.Conn, error)  { return cleanupConn{}, nil }
func (cleanupConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unexpected prepare") }
func (cleanupConn) Close() error                        { return nil }
func (cleanupConn) Begin() (driver.Tx, error)           { return cleanupTx{}, nil }
func (cleanupConn) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	return nil, errCleanupWrite
}
func (cleanupTx) Commit() error   { return nil }
func (cleanupTx) Rollback() error { return errCleanupRollback }
func init()                       { sql.Register("cleanup-failure-fixture", cleanupDriver{}) }
func TestUpsertBatchPreservesWriteAndRollbackFailures(t *testing.T) {
	db, err := sql.Open("cleanup-failure-fixture", "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, db)
	s := &Store{db: db}
	stored, _, err := s.UpsertBatch("fixture", []json.RawMessage{json.RawMessage("{\"id\":\"fixture\"}")})
	if stored != 0 || !errors.Is(err, errCleanupWrite) || !errors.Is(err, errCleanupRollback) {
		t.Fatalf("lost transaction failure: stored=%d err=%v", stored, err)
	}
}
func TestUpsertBatchCommittedTransactionIsNotCleanupFailure(t *testing.T) {
	db, err := sql.Open("cleanup-failure-fixture", "")
	if err != nil {
		t.Fatal(err)
	}
	defer closeTestResource(t, db)
	s := &Store{db: db}
	if _, _, err := s.UpsertBatch("fixture", nil); err != nil {
		t.Fatalf("committed transaction must ignore ErrTxDone: %v", err)
	}
}
