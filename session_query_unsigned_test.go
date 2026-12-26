// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"xorm.io/xorm/core"
)

// typedRowsConnector serves one canned column with a MySQL type name, so the
// scan path can be tested without a MySQL server.
type typedRowsConnector struct {
	dbType string
	values []driver.Value
}

func (c *typedRowsConnector) Connect(context.Context) (driver.Conn, error) {
	return &typedRowsConn{c}, nil
}
func (c *typedRowsConnector) Driver() driver.Driver { return nil }

type typedRowsConn struct{ c *typedRowsConnector }

func (*typedRowsConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("not implemented")
}
func (*typedRowsConn) Close() error              { return nil }
func (*typedRowsConn) Begin() (driver.Tx, error) { return nil, errors.New("not implemented") }
func (c *typedRowsConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &typedRows{dbType: c.c.dbType, values: c.c.values}, nil
}

type typedRows struct {
	dbType string
	values []driver.Value
}

func (*typedRows) Columns() []string                          { return []string{"v"} }
func (*typedRows) Close() error                               { return nil }
func (r *typedRows) ColumnTypeDatabaseTypeName(int) string    { return r.dbType }
func (*typedRows) ColumnTypeNullable(int) (nullable, ok bool) { return true, true }
func (r *typedRows) Next(dest []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	dest[0], r.values = r.values[0], r.values[1:]
	return nil
}

func newTypedRowsEngine(t *testing.T, dbType string, values ...driver.Value) *Engine {
	t.Helper()
	db := sql.OpenDB(&typedRowsConnector{dbType: dbType, values: values})
	e, err := NewEngineWithDB("mysql", "root:@tcp(fake)/test", core.FromDB(db))
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Close() })
	return e
}

func TestQueryInterfaceMySQLInt(t *testing.T) {
	for _, tt := range []struct {
		name   string
		dbType string
		value  driver.Value
		want   any
	}{
		// []byte is the MySQL text protocol, int64 the binary (prepared) one.
		{"unsigned reported value", "UNSIGNED INT", []byte("3232238133"), int64(3232238133)},
		{"unsigned reported value binary", "UNSIGNED INT", int64(3232238133), int64(3232238133)},
		{"unsigned max", "UNSIGNED INT", []byte("4294967295"), int64(math.MaxUint32)},
		{"unsigned max binary", "UNSIGNED INT", int64(math.MaxUint32), int64(math.MaxUint32)},
		{"unsigned first above int32", "UNSIGNED INT", []byte("2147483648"), int64(math.MaxInt32 + 1)},
		// everything that used to work keeps its type
		{"unsigned int32 max", "UNSIGNED INT", []byte("2147483647"), int32(math.MaxInt32)},
		{"unsigned zero", "UNSIGNED INT", []byte("0"), int32(0)},
		{"unsigned null", "UNSIGNED INT", nil, int32(0)},
		{"signed max", "INT", []byte("2147483647"), int32(math.MaxInt32)},
		{"signed min", "INT", []byte("-2147483648"), int32(math.MinInt32)},
		{"signed null", "INT", nil, int32(0)},
		{"unsigned mediumint max", "UNSIGNED MEDIUMINT", []byte("16777215"), int32(16777215)},
		{"unsigned bigint", "UNSIGNED BIGINT", []byte("3232238133"), int64(3232238133)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := newTypedRowsEngine(t, tt.dbType, tt.value)

			rows, err := e.QueryInterface("select v from t")
			require.NoError(t, err)
			require.Equal(t, []map[string]any{{"v": tt.want}}, rows)

			// Get into a map or a slice uses the same scan containers.
			m := map[string]any{}
			has, err := e.SQL("select v from t").Get(&m)
			require.NoError(t, err)
			require.True(t, has)
			require.Equal(t, map[string]any{"v": tt.want}, m)

			var s []any
			has, err = e.SQL("select v from t").Get(&s)
			require.NoError(t, err)
			require.True(t, has)
			require.Equal(t, []any{tt.want}, s)
		})
	}
}

func TestQueryInterfaceMySQLUnsignedIntRows(t *testing.T) {
	e := newTypedRowsEngine(t, "UNSIGNED INT", []byte("3232238133"), nil, []byte("7"))
	rows, err := e.QueryInterface("select v from t")
	require.NoError(t, err)
	require.Equal(t, []map[string]any{{"v": int64(3232238133)}, {"v": int32(0)}, {"v": int32(7)}}, rows)
}

func TestQueryInterfaceMySQLSignedIntStillRejectsOverflow(t *testing.T) {
	e := newTypedRowsEngine(t, "INT", []byte("3232238133"))
	_, err := e.QueryInterface("select v from t")
	require.ErrorContains(t, err, "value out of range")
}
