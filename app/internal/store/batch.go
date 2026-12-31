package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
)

// batchTx is a write transaction for hundreds of listens. Those ask the same twenty questions over and over, and reading the SQL
// anew each time took almost half of an import: here every question is prepared once. It runs on a connection of its own instead
// of in a sql.Tx, which starts a goroutine for every answer.
type batchTx struct {
	c     *sql.Conn
	stmts map[string]*sql.Stmt
	done  bool
}

func (s *Store) beginBatch() (*batchTx, error) {
	c, err := s.DB.Conn(context.Background())
	if err != nil {
		return nil, err
	}
	if _, err := c.ExecContext(context.Background(), `BEGIN IMMEDIATE`); err != nil {
		return nil, errors.Join(err, c.Close())
	}
	return &batchTx{c: c, stmts: map[string]*sql.Stmt{}}, nil
}

func (t *batchTx) prepared(q string) (*sql.Stmt, error) {
	if st, ok := t.stmts[q]; ok {
		return st, nil
	}
	st, err := t.c.PrepareContext(context.Background(), q)
	if err == nil {
		t.stmts[q] = st
	}
	return st, err
}

func (t *batchTx) Exec(q string, args ...any) (sql.Result, error) {
	st, err := t.prepared(q)
	if err != nil {
		return nil, err
	}
	return st.Exec(args...)
}

func (t *batchTx) Query(q string, args ...any) (*sql.Rows, error) {
	st, err := t.prepared(q)
	if err != nil {
		return nil, err
	}
	return st.Query(args...)
}

func (t *batchTx) QueryRow(q string, args ...any) *sql.Row {
	st, err := t.prepared(q)
	if err != nil {
		return t.c.QueryRowContext(context.Background(), q, args...) // it carries the error
	}
	return st.QueryRow(args...)
}

func (t *batchTx) Commit() error {
	if _, err := t.c.ExecContext(context.Background(), `COMMIT`); err != nil {
		return err // Rollback follows
	}
	return t.close()
}

// Rollback does nothing after a Commit. When it fails the connection is thrown away, so nobody gets one with an open transaction.
func (t *batchTx) Rollback() {
	if t.done {
		return
	}
	if _, err := t.c.ExecContext(context.Background(), `ROLLBACK`); err != nil {
		_ = t.c.Raw(func(any) error { return driver.ErrBadConn })
	}
	_ = t.close()
}

func (t *batchTx) close() error {
	t.done = true
	for _, st := range t.stmts {
		_ = st.Close()
	}
	return t.c.Close()
}
