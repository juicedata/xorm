// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"xorm.io/xorm/core"
)

// nullabilityConnector serves a single one-column row and reports the given
// nullability, which selects the scan path taken by Get. go-sqlite3 can't be
// used for this because it reports every column as nullable.
type nullabilityConnector struct {
	value               driver.Value
	nullable, supported bool
}

func (c *nullabilityConnector) Connect(context.Context) (driver.Conn, error) {
	return &nullabilityConn{c}, nil
}
func (c *nullabilityConnector) Driver() driver.Driver { return nil }

type nullabilityConn struct{ c *nullabilityConnector }

func (*nullabilityConn) Prepare(string) (driver.Stmt, error) { return nil, driver.ErrSkip }
func (*nullabilityConn) Close() error                        { return nil }
func (*nullabilityConn) Begin() (driver.Tx, error)           { return nil, driver.ErrSkip }
func (c *nullabilityConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &nullabilityRows{c: c.c}, nil
}

type nullabilityRows struct {
	c    *nullabilityConnector
	done bool
}

func (*nullabilityRows) Columns() []string { return []string{"maxid"} }
func (*nullabilityRows) Close() error      { return nil }
func (r *nullabilityRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.c.value
	return nil
}

func (r *nullabilityRows) ColumnTypeNullable(int) (nullable, ok bool) {
	return r.c.nullable, r.c.supported
}

func getSingleValue(t *testing.T, c *nullabilityConnector, dest any) {
	t.Helper()
	e, err := NewEngineWithDB("sqlite3", ":memory:", core.FromDB(sql.OpenDB(c)))
	require.NoError(t, err)
	defer e.Close()
	has, err := e.SQL("SELECT max(id) AS maxid FROM t").Get(dest)
	require.NoError(t, err)
	require.True(t, has)
}

// https://gitea.com/xorm/xorm/issues/2097
func TestGetNamedUint(t *testing.T) {
	type (
		id64 uint64
		id32 uint32
		id16 uint16
		id8  uint8
		id   uint
	)

	for _, mode := range []struct {
		name                string
		nullable, supported bool
	}{
		{"not null", false, true},
		{"nullable", true, true},
		{"unknown nullability", false, false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			var (
				v64 id64
				v32 id32
				v16 id16
				v8  id8
				v   id
				u32 uint32
			)
			for _, tt := range []struct {
				src  driver.Value
				dest any
				want uint64
				got  func() uint64
			}{
				// Above MaxInt64: drivers return it as uint64 or as text.
				{uint64(math.MaxUint64), &v64, math.MaxUint64, func() uint64 { return uint64(v64) }},
				{[]byte("18446744073709551615"), &v64, math.MaxUint64, func() uint64 { return uint64(v64) }},
				{int64(math.MaxUint32), &v32, math.MaxUint32, func() uint64 { return uint64(v32) }},
				{int64(math.MaxUint16), &v16, math.MaxUint16, func() uint64 { return uint64(v16) }},
				{int64(math.MaxUint8), &v8, math.MaxUint8, func() uint64 { return uint64(v8) }},
				{int64(math.MaxUint32), &v, math.MaxUint32, func() uint64 { return uint64(v) }},
				{int64(math.MaxUint32), &u32, math.MaxUint32, func() uint64 { return uint64(u32) }},
			} {
				v64, v32, v16, v8, v, u32 = 0, 0, 0, 0, 0, 0
				getSingleValue(t, &nullabilityConnector{tt.src, mode.nullable, mode.supported}, tt.dest)
				require.Equal(t, tt.want, tt.got(), "%T from %T", tt.dest, tt.src)
			}
		})
	}

	t.Run("NULL", func(t *testing.T) {
		// Named types are zeroed, like named signed integers.
		v64, v32, v16, v8, v := id64(7), id32(7), id16(7), id8(7), id(7)
		for _, dest := range []any{&v64, &v32, &v16, &v8, &v} {
			getSingleValue(t, &nullabilityConnector{nil, true, true}, dest)
		}
		require.Zero(t, v64)
		require.Zero(t, v32)
		require.Zero(t, v16)
		require.Zero(t, v8)
		require.Zero(t, v)

		// Builtin types are left untouched, uint32 included.
		u32, u16 := uint32(7), uint16(7)
		getSingleValue(t, &nullabilityConnector{nil, true, true}, &u32)
		getSingleValue(t, &nullabilityConnector{nil, true, true}, &u16)
		require.EqualValues(t, 7, u32)
		require.EqualValues(t, 7, u16)
	})
}
