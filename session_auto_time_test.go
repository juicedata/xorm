// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type (
	autoTimeWrapper struct {
		sql.NullTime
		Note string
	}
	autoTimeNested  struct{ autoTimeWrapper }
	autoTimeDefined sql.NullTime
	autoTimeAlias   time.Time
)

type autoTimeBean struct {
	ID        int64           `xorm:"pk 'id'"`
	Name      string          `xorm:"'name'"`
	Created   autoTimeWrapper `xorm:"DATETIME created"`
	Updated   sql.NullTime    `xorm:"DATETIME updated"`
	DeletedAt autoTimeWrapper `xorm:"DATETIME deleted"`
}

func newAutoTimeEngine(t *testing.T, beans ...any) *Engine {
	t.Helper()
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { e.Close() })
	e.SetMaxOpenConns(1)
	require.NoError(t, e.Sync(beans...))
	return e
}

func requireAutoTime(t *testing.T, start time.Time, got sql.NullTime) {
	t.Helper()
	require.True(t, got.Valid)
	require.WithinRange(t, got.Time, start, time.Now())
}

func TestAutoTimeNullTime(t *testing.T) {
	e := newAutoTimeEngine(t, new(autoTimeBean))
	start := time.Now()

	bean := autoTimeBean{ID: 1, Name: "a", Created: autoTimeWrapper{Note: "keep"}}
	n, err := e.Insert(&bean)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	requireAutoTime(t, start, bean.Created.NullTime)
	requireAutoTime(t, start, bean.Updated)
	require.Equal(t, "keep", bean.Created.Note)
	require.False(t, bean.DeletedAt.Valid)

	duplicate := autoTimeBean{ID: 1}
	_, err = e.Insert(&duplicate)
	require.Error(t, err)
	require.False(t, duplicate.Created.Valid)
	require.False(t, duplicate.Updated.Valid)

	// Cols takes a different path through Update than updating by bean.
	for _, cols := range [][]string{nil, {"name"}, {"name", "updated"}} {
		update := autoTimeBean{Name: "b"}
		start = time.Now()
		n, err = e.ID(1).Cols(cols...).Update(&update)
		require.NoError(t, err)
		require.EqualValues(t, 1, n)
		requireAutoTime(t, start, update.Updated)
		require.False(t, update.Created.Valid)
	}

	var stored autoTimeBean
	has, err := e.ID(1).Get(&stored)
	require.NoError(t, err)
	require.True(t, has)
	require.Equal(t, "b", stored.Name)
	require.True(t, stored.Created.Valid)
	require.WithinDuration(t, bean.Created.Time, stored.Created.Time, time.Second)
	require.True(t, stored.Updated.Valid)

	deleted := autoTimeBean{DeletedAt: autoTimeWrapper{Note: "keep"}}
	start = time.Now()
	n, err = e.ID(1).Delete(&deleted)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	requireAutoTime(t, start, deleted.DeletedAt.NullTime)
	require.Equal(t, "keep", deleted.DeletedAt.Note)
}

func TestAutoTimeNullTimeBatch(t *testing.T) {
	e := newAutoTimeEngine(t, new(autoTimeBean))
	start := time.Now()
	check := func(bean autoTimeBean, note string) {
		t.Helper()
		requireAutoTime(t, start, bean.Created.NullTime)
		requireAutoTime(t, start, bean.Updated)
		require.Equal(t, note, bean.Created.Note)
	}

	values := []autoTimeBean{
		{ID: 1, Created: autoTimeWrapper{Note: "one"}},
		{ID: 2, Created: autoTimeWrapper{Note: "two"}},
	}
	_, err := e.Insert(&values)
	require.NoError(t, err)
	check(values[0], "one")
	check(values[1], "two")

	// Nullable replaces the zero field value used as argument, not the field.
	pointers := []*autoTimeBean{{ID: 3}, {ID: 4, Created: autoTimeWrapper{Note: "four"}}}
	_, err = e.Nullable("created", "updated").Insert(pointers)
	require.NoError(t, err)
	check(*pointers[0], "")
	check(*pointers[1], "four")
}

func TestAutoTimeOtherTypes(t *testing.T) {
	type autoTimeOthers struct {
		ID      int64           `xorm:"pk 'id'"`
		Nested  autoTimeNested  `xorm:"DATETIME created 'nested'"`
		Defined autoTimeDefined `xorm:"DATETIME created 'defined'"`
		Plain   time.Time       `xorm:"created 'plain'"`
		Alias   autoTimeAlias   `xorm:"DATETIME created 'alias'"`
		Unix    int64           `xorm:"created 'unix'"`
		Uint    uint32          `xorm:"created 'uint'"`
		Pointer *time.Time      `xorm:"created 'pointer'"`
	}
	e := newAutoTimeEngine(t, new(autoTimeOthers))
	start := time.Now()
	var bean autoTimeOthers
	bean.Nested.Note = "keep"
	_, err := e.Insert(&bean)
	require.NoError(t, err)
	requireAutoTime(t, start, bean.Nested.NullTime)
	require.Equal(t, "keep", bean.Nested.Note)
	requireAutoTime(t, start, sql.NullTime(bean.Defined))
	require.WithinRange(t, bean.Plain, start, time.Now())
	require.WithinRange(t, time.Time(bean.Alias), start, time.Now())
	require.GreaterOrEqual(t, bean.Unix, start.Unix())
	require.GreaterOrEqual(t, int64(bean.Uint), start.Unix())
	require.Nil(t, bean.Pointer) // pointers have never been written back
}

func TestEmbeddedNullTimeWriteback(t *testing.T) {
	type wrapper struct{ *sql.NullTime }
	var w wrapper
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	setNullTime(reflect.ValueOf(&w).Elem(), now)
	require.NotNil(t, w.NullTime)
	require.Equal(t, sql.NullTime{Time: now, Valid: true}, *w.NullTime)
	original := w.NullTime
	setNullTime(reflect.ValueOf(&w).Elem(), now.Add(time.Hour))
	require.Same(t, original, w.NullTime)
	require.Equal(t, now.Add(time.Hour), original.Time)

	var unrelated struct{ NullTime sql.NullTime }
	setNullTime(reflect.ValueOf(&unrelated).Elem(), now)
	require.False(t, unrelated.NullTime.Valid)
	var nested struct{ *autoTimeWrapper }
	setNullTime(reflect.ValueOf(&nested).Elem(), now)
	require.Nil(t, nested.autoTimeWrapper)
}
