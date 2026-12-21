//go:build !unit && !integration

package migrate

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
)

// errFake is the error the fake database returns when told to fail.
var errFake = errors.New("fake database failure")

// fakeDB is an in-memory stand-in for PostgreSQL. It records every
// statement and answers the query for applied migrations. Its fields tell it
// where to fail.
type fakeDB struct {
	failOn       string
	log          []string
	records      [][]driver.Value
	mu           sync.Mutex
	failOpen     bool
	failBegin    bool
	failCommit   bool
	failRollback bool
	failRows     bool
}

// newFakeDB returns a fake database that fails nowhere and holds the given
// schema_migration rows, each a version and a name.
func newFakeDB(records ...[]driver.Value) *fakeDB {
	return &fakeDB{
		failOn:       "",
		log:          nil,
		records:      records,
		mu:           sync.Mutex{},
		failOpen:     false,
		failBegin:    false,
		failCommit:   false,
		failRollback: false,
		failRows:     false,
	}
}

func (db *fakeDB) record(entry string) {
	db.mu.Lock()
	defer db.mu.Unlock()

	db.log = append(db.log, entry)
}

func (db *fakeDB) statements() []string {
	db.mu.Lock()
	defer db.mu.Unlock()

	return append([]string(nil), db.log...)
}

func (db *fakeDB) fails(query string) bool {
	return db.failOn != "" && strings.Contains(query, db.failOn)
}

// open returns a *sql.DB backed by the fake database.
func (db *fakeDB) open(t *testing.T) *sql.DB {
	t.Helper()

	database := sql.OpenDB(fakeConnector{db: db})

	t.Cleanup(func() { _ = database.Close() })

	return database
}

type fakeConnector struct {
	db *fakeDB
}

func (c fakeConnector) Connect(context.Context) (driver.Conn, error) {
	if c.db.failOpen {
		return nil, errFake
	}

	return &fakeConn{db: c.db}, nil
}

func (fakeConnector) Driver() driver.Driver { return fakeDriver{} }

type fakeDriver struct{}

func (fakeDriver) Open(string) (driver.Conn, error) {
	return nil, errFake
}

type fakeConn struct {
	db *fakeDB
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return &fakeStmt{db: c.db, query: query}, nil
}

func (*fakeConn) Close() error { return nil }

func (c *fakeConn) Begin() (driver.Tx, error) {
	if c.db.failBegin {
		return nil, errFake
	}

	c.db.record("BEGIN")

	return &fakeTx{db: c.db}, nil
}

type fakeTx struct {
	db *fakeDB
}

func (tx *fakeTx) Commit() error {
	if tx.db.failCommit {
		return errFake
	}

	tx.db.record("COMMIT")

	return nil
}

func (tx *fakeTx) Rollback() error {
	if tx.db.failRollback {
		return errFake
	}

	tx.db.record("ROLLBACK")

	return nil
}

type fakeStmt struct {
	db    *fakeDB
	query string
}

// none is the length of an empty list, and the index of the first item.
const none = 0

// anyInputs tells database/sql not to check the number of arguments.
const anyInputs = -1

func (*fakeStmt) Close() error  { return nil }
func (*fakeStmt) NumInput() int { return anyInputs }

func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	if s.db.fails(s.query) {
		return nil, errFake
	}

	entry := s.query
	if len(args) > none {
		entry += fmt.Sprint(args)
	}

	s.db.record(entry)

	return driver.ResultNoRows, nil
}

func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	if s.db.fails(s.query) {
		return nil, errFake
	}

	s.db.record(s.query)

	return &fakeRows{
		values: append([][]driver.Value(nil), s.db.records...),
		next:   none,
		fail:   s.db.failRows,
	}, nil
}

type fakeRows struct {
	values [][]driver.Value
	next   int
	fail   bool
}

func (*fakeRows) Columns() []string { return []string{"version", "name"} }
func (*fakeRows) Close() error      { return nil }

func (r *fakeRows) Next(dest []driver.Value) error {
	if r.fail {
		return errFake
	}

	if r.next == len(r.values) {
		return io.EOF
	}

	copy(dest, r.values[r.next])
	r.next++

	return nil
}
