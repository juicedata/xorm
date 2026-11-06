// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package dialects

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"xorm.io/xorm/core"
	"xorm.io/xorm/schemas"
)

// fakeResult is the canned answer of the fake driver for queries containing match.
type fakeResult struct {
	match string
	cols  []string
	rows  [][]driver.Value
	err   error
}

type fakeState struct {
	mu      sync.Mutex
	results []fakeResult
	queries []string
}

func (s *fakeState) lookup(q string) (fakeResult, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries = append(s.queries, q)
	for _, r := range s.results {
		if strings.Contains(q, r.match) {
			return r, true
		}
	}
	return fakeResult{}, false
}

var (
	fakeStates   = map[string]*fakeState{}
	fakeStatesMu sync.Mutex
)

type fakeDriver struct{}

func (fakeDriver) Open(name string) (driver.Conn, error) {
	fakeStatesMu.Lock()
	defer fakeStatesMu.Unlock()
	return &fakeConn{state: fakeStates[name]}, nil
}

type fakeConn struct{ state *fakeState }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	return &fakeStmt{conn: c, query: query}, nil
}
func (c *fakeConn) Close() error              { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) { return nil, errors.New("unsupported") }

type fakeStmt struct {
	conn  *fakeConn
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return nil, errors.New("unsupported")
}
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	r, ok := s.conn.state.lookup(s.query)
	if !ok {
		return &fakeRows{}, nil
	}
	if r.err != nil {
		return nil, r.err
	}
	return &fakeRows{cols: r.cols, rows: r.rows}, nil
}

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.pos])
	r.pos++
	return nil
}

func init() {
	sql.Register("dialects-fake", fakeDriver{})
}

// newFakeQueryer returns a queryer answering with the given canned results.
func newFakeQueryer(t *testing.T, results ...fakeResult) (*core.DB, *fakeState) {
	t.Helper()
	state := &fakeState{results: results}
	fakeStatesMu.Lock()
	fakeStates[t.Name()] = state
	fakeStatesMu.Unlock()
	db, err := core.Open("dialects-fake", t.Name())
	assert.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db, state
}

func TestDialectVersion(t *testing.T) {
	tests := []struct {
		name    string
		db      schemas.DBType
		match   string
		cols    []string
		row     []driver.Value
		want    schemas.Version
		wantErr bool
	}{
		{"sqlite", schemas.SQLITE, "sqlite_version", []string{"v"}, []driver.Value{"3.40.0"},
			schemas.Version{Number: "3.40.0", Edition: "sqlite"}, false},
		{"mysql", schemas.MYSQL, "@@VERSION", []string{"v"}, []driver.Value{"8.0.33"},
			schemas.Version{Number: "8.0.33"}, false},
		{"mariadb", schemas.MYSQL, "@@VERSION", []string{"v"}, []driver.Value{"10.6.12-MariaDB"},
			schemas.Version{Number: "10.6.12", Edition: "MariaDB"}, false},
		{"tidb", schemas.MYSQL, "@@VERSION", []string{"v"}, []driver.Value{"5.7.25-TiDB-v3.0.3"},
			schemas.Version{Number: "3.0.3", Level: "5.7.25", Edition: "TiDB"}, false},
		{"postgres", schemas.POSTGRES, "version()", []string{"v"},
			[]driver.Value{"PostgreSQL 15.3 on x86_64-pc-linux-gnu, compiled by gcc"},
			schemas.Version{Number: "15.3", Level: "x86_64-pc-linux-gnu, compiled by gcc", Edition: "PostgreSQL"}, false},
		{"postgres-windows", schemas.POSTGRES, "version()", []string{"v"},
			[]driver.Value{"PostgreSQL 15.3, compiled by Visual C++ build 1914, 64-bit"},
			schemas.Version{Number: "15.3", Level: " compiled by Visual C++ build 1914", Edition: "PostgreSQL"}, false},
		{"cockroach", schemas.POSTGRES, "version()", []string{"v"},
			[]driver.Value{"CockroachDB CCL v19.2.4 (x86_64-unknown-linux-gnu, built"},
			schemas.Version{Number: "19.2.4", Edition: "CockroachDB"}, false},
		{"mssql", schemas.MSSQL, "SERVERPROPERTY", []string{"a", "b", "c"},
			[]driver.Value{"14.0.3048.4", "RTM", "Developer Edition"},
			schemas.Version{Number: "14.0.3048.4", Level: "RTM", Edition: "Developer Edition"}, false},
		{"oracle", schemas.ORACLE, "v$version", []string{"v"}, []driver.Value{"Oracle Database 19c"},
			schemas.Version{Number: "Oracle Database 19c"}, false},
		{"dameng", schemas.DAMENG, "V$VERSION", []string{"v"}, []driver.Value{"8.1.2"},
			schemas.Version{Number: "8.1.2"}, false},
		{"gbase8s", schemas.GBASE8S, "dbinfo", []string{"v"}, []driver.Value{"GBase Server Version 12.10.FC4G1TL"},
			schemas.Version{Number: "12.10.FC4G1TL", Edition: "GBase 8s"}, false},
		{"gbase8s-raw", schemas.GBASE8S, "dbinfo", []string{"v"}, []driver.Value{"12.10"},
			schemas.Version{Number: "12.10", Edition: "GBase 8s"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := openTestDialect(t, tt.db)
			q, _ := newFakeQueryer(t, fakeResult{match: tt.match, cols: tt.cols, rows: [][]driver.Value{tt.row}})
			v, err := d.Version(context.Background(), q)
			assert.NoError(t, err)
			if assert.NotNil(t, v) {
				assert.Equal(t, tt.want, *v)
			}
		})
	}
}

func TestDialectVersionErrors(t *testing.T) {
	for _, db := range allDBTypes {
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)

			// no rows
			q, _ := newFakeQueryer(t)
			_, err := d.Version(context.Background(), q)
			assert.Error(t, err)

			// query error
			boom := errors.New("boom")
			q2, _ := newFakeQueryer(t, fakeResult{match: "", err: boom})
			_, err = d.Version(context.Background(), q2)
			assert.Error(t, err)
		})
	}
}

func TestDialectExistChecks(t *testing.T) {
	for _, db := range allDBTypes {
		t.Run(string(db), func(t *testing.T) {
			d := openTestDialect(t, db)

			// every query returns one row
			cols := []string{"x"}
			if db == schemas.SQLITE {
				// sqlite inspects the column names of "SELECT * FROM t LIMIT 0"
				cols = []string{"id", "name"}
			}
			row := []driver.Value{"1", "n"}[:len(cols)]
			found, state := newFakeQueryer(t, fakeResult{match: "", cols: cols, rows: [][]driver.Value{row}})
			ok, err := d.IsTableExist(found, context.Background(), "user")
			assert.NoError(t, err)
			assert.True(t, ok)
			ok, err = d.IsColumnExist(found, context.Background(), "user", "name")
			assert.NoError(t, err)
			assert.True(t, ok)
			assert.Len(t, state.queries, 2)

			// no rows at all
			missing, _ := newFakeQueryer(t)
			ok, err = d.IsTableExist(missing, context.Background(), "user")
			assert.NoError(t, err)
			assert.False(t, ok)
			ok, err = d.IsColumnExist(missing, context.Background(), "user", "name")
			assert.NoError(t, err)
			assert.False(t, ok)

			// query errors are returned
			failing, _ := newFakeQueryer(t, fakeResult{match: "", err: errors.New("boom")})
			_, err = d.IsTableExist(failing, context.Background(), "user")
			assert.Error(t, err)
			_, err = d.IsColumnExist(failing, context.Background(), "user", "name")
			assert.Error(t, err)
		})
	}
}
