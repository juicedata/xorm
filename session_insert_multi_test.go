// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/contexts"
	"xorm.io/xorm/dialects"
)

type insertCapture struct {
	stop error
	sqls []string
	args [][]any
}

func (c *insertCapture) BeforeProcess(h *contexts.ContextHook) (context.Context, error) {
	return h.Ctx, c.stop
}

func (c *insertCapture) AfterProcess(h *contexts.ContextHook) error {
	c.sqls = append(c.sqls, h.SQL)
	c.args = append(c.args, append([]any(nil), h.Args...))
	return nil
}

func (c *insertCapture) last() (string, []any) {
	return c.sqls[len(c.sqls)-1], c.args[len(c.args)-1]
}

type batchInsertRow struct {
	ID      int64 `xorm:"pk autoincr 'id'"`
	Name    string
	Note    string `xorm:"null"`
	Skip    string
	FromDB  string    `xorm:"<- 'from_db'"`
	Deleted time.Time `xorm:"deleted"`

	setID  int64
	before int
	after  int
}

func (r *batchInsertRow) BeforeInsert() {
	r.before++
	if r.setID != 0 {
		r.ID = r.setID
	}
}

func (r *batchInsertRow) AfterInsert() { r.after++ }

func TestBatchInsertColumnOptions(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	e.SetMaxOpenConns(1)
	require.NoError(t, e.Sync(new(batchInsertRow)))
	capture := &insertCapture{}
	e.AddHook(capture)

	// Zero auto increment IDs are left out, Omit, <- and deleted columns
	// are skipped and nullable zero values become NULL.
	rows := []*batchInsertRow{{Name: "a"}, {Name: "b", Note: "x", Skip: "s"}}
	n, err := e.Omit("skip").Nullable("note").Insert(rows)
	require.NoError(t, err)
	require.EqualValues(t, 2, n)
	sql, args := capture.last()
	require.Equal(t, "INSERT INTO `batch_insert_row` (`name`,`note`) VALUES (?, ?),(?, ?)", sql)
	require.Equal(t, []any{"a", nil, "b", "x"}, args)
	for _, row := range rows {
		require.Equal(t, 1, row.before)
		require.Equal(t, 1, row.after)
	}

	// IDs assigned by BeforeInsert are inserted.
	rows = []*batchInsertRow{{Name: "c", setID: 10}, {Name: "d", setID: 11}}
	_, err = e.Cols("id", "name").Insert(rows)
	require.NoError(t, err)
	sql, args = capture.last()
	require.Equal(t, "INSERT INTO `batch_insert_row` (`id`,`name`) VALUES (?, ?),(?, ?)", sql)
	require.Equal(t, []any{int64(10), "c", int64(11), "d"}, args)

	// A non-zero auto increment value still honours Cols.
	rows = []*batchInsertRow{{ID: 20, Name: "e", Note: "n"}}
	_, err = e.Cols("name").Insert(rows)
	require.NoError(t, err)
	sql, args = capture.last()
	require.Equal(t, "INSERT INTO `batch_insert_row` (`name`) VALUES (?)", sql)
	require.Equal(t, []any{"e"}, args)

	var stored []batchInsertRow
	require.NoError(t, e.Cols("id", "name", "note", "skip").OrderBy("id").Find(&stored))
	require.Len(t, stored, 5)
	require.Equal(t, []int64{1, 2, 10, 11, 12}, []int64{stored[0].ID, stored[1].ID, stored[2].ID, stored[3].ID, stored[4].ID})
	require.Empty(t, stored[1].Skip)
	require.Equal(t, "x", stored[1].Note)
}

type BatchInsertInner struct {
	Extra string
}

type batchInsertNested struct {
	ID                int64 `xorm:"pk autoincr 'id'"`
	Name              string
	*BatchInsertInner `xorm:"extends"`
}

func TestBatchInsertNestedPointer(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	require.NoError(t, e.Sync(new(batchInsertNested)))

	// Filtered nested columns are still read, which allocates nil
	// embedded pointers as before.
	rows := []batchInsertNested{{Name: "a"}, {Name: "b"}}
	_, err = e.Omit("extra").Insert(&rows)
	require.NoError(t, err)
	for _, row := range rows {
		require.NotNil(t, row.BatchInsertInner)
	}
}

func TestBatchInsertCapacity(t *testing.T) {
	require.Equal(t, 4000, batchInsertCapacity(1000, 4))
	require.Zero(t, batchInsertCapacity(1000, 0))
	require.Equal(t, 1<<16, batchInsertCapacity(math.MaxInt, 1))
	require.Equal(t, 1<<16, batchInsertCapacity(math.MaxInt, 2))
}

func TestBatchInsertBeforeColumnOptions(t *testing.T) {
	type auditRow struct {
		Name   string
		Secret string `xorm:"null"`
	}
	for _, tc := range []struct {
		name   string
		value  string
		before func(*Session)
	}{
		{"Omit", "private", func(s *Session) { s.Omit("secret") }},
		{"Cols", "private", func(s *Session) { s.Cols("name") }},
		{"Nullable", "", func(s *Session) { s.Nullable("secret") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := NewEngine("sqlite3", ":memory:")
			require.NoError(t, err)
			defer e.Close()
			require.NoError(t, e.Sync(new(auditRow)))
			s := e.NewSession()
			defer s.Close()
			s.Before(func(any) { tc.before(s) })
			n, err := s.Insert([]auditRow{{"a", tc.value}, {"b", tc.value}})
			require.NoError(t, err)
			require.EqualValues(t, 2, n)
			var count int
			require.NoError(t, e.DB().DB.QueryRow("SELECT COUNT(secret) FROM audit_row").Scan(&count))
			require.Zero(t, count)
		})
	}
}

type batchSequenceDialect struct{ dialects.Dialect }

func (d batchSequenceDialect) Features() *dialects.DialectFeatures {
	f := *d.Dialect.Features()
	f.AutoincrMode = dialects.SequenceAutoincrMode
	return &f
}

func TestBatchInsertSequencePlaceholders(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	e.dialect = batchSequenceDialect{e.dialect}
	// Inspect generated SQL before SQLite tries to execute a sequence expression.
	stop := errors.New("stop before execution")
	e.AddHook(&insertCapture{stop: stop})
	s := e.NewSession()
	defer s.Close()
	_, err = s.Cols("id", "name").Insert([]batchInsertRow{{Name: "a"}, {ID: 12, Name: "b"}, {Name: "c"}})
	require.ErrorIs(t, err, stop)
	query, args := s.LastSQL()
	require.Contains(t, query, "VALUES (SEQ_BATCH_INSERT_ROW.nextval, ?),(?, ?),(SEQ_BATCH_INSERT_ROW.nextval, ?)")
	require.Equal(t, []any{"a", int64(12), "b", "c"}, args)
}
