// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type nowFuncRecord struct {
	ID      int64 `xorm:"pk 'id'"`
	Name    string
	Manual  time.Time
	Created time.Time `xorm:"created"`
	Updated time.Time `xorm:"updated"`
	Deleted time.Time `xorm:"deleted"`
}

func newNowFuncEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Close() })
	// every connection to :memory: opens its own database
	e.SetMaxOpenConns(1)
	require.NoError(t, e.Sync(new(nowFuncRecord)))
	return e
}

func loadNowFuncRecord(t *testing.T, e *Engine, id int64) *nowFuncRecord {
	t.Helper()
	var r nowFuncRecord
	has, err := e.ID(id).Unscoped().Get(&r)
	require.NoError(t, err)
	require.True(t, has)
	return &r
}

func TestSetNowFuncAutoTime(t *testing.T) {
	e := newNowFuncEngine(t)
	appTZ := time.FixedZone("app", 8*3600)
	e.SetTZLocation(appTZ)
	e.SetTZDatabase(time.FixedZone("db", -5*3600))

	// requireTime checks both the instant and the application time zone.
	requireTime := func(expected, actual time.Time) {
		t.Helper()
		require.Equal(t, expected.In(appTZ).Format(time.RFC3339), actual.Format(time.RFC3339))
	}

	now := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	e.SetNowFunc(func() time.Time { return now })

	// insert
	created := now
	manual := time.Date(1999, 1, 2, 3, 4, 5, 0, time.UTC)
	one := &nowFuncRecord{ID: 1, Name: "one", Manual: manual}
	_, err := e.Insert(one)
	require.NoError(t, err)
	batch := []*nowFuncRecord{{ID: 2, Name: "two"}, {ID: 3, Name: "three"}}
	_, err = e.Insert(batch)
	require.NoError(t, err)
	for _, r := range append(batch, one) {
		stored := loadNowFuncRecord(t, e, r.ID)
		for _, got := range []*nowFuncRecord{r, stored} {
			requireTime(created, got.Created)
			requireTime(created, got.Updated)
			require.True(t, got.Deleted.IsZero())
		}
	}
	requireTime(manual, loadNowFuncRecord(t, e, 1).Manual)

	// the column is written in the database time zone
	raw, err := e.QueryString("SELECT CAST(created AS TEXT) AS created FROM now_func_record WHERE id = 1")
	require.NoError(t, err)
	require.Equal(t, "2001-02-02 23:05:06", raw[0]["created"])

	// struct and map updates
	now = now.Add(time.Hour)
	change := &nowFuncRecord{Name: "changed"}
	_, err = e.ID(1).Update(change)
	require.NoError(t, err)
	requireTime(now, change.Updated)
	_, err = e.Table(new(nowFuncRecord)).ID(2).Update(map[string]any{"name": "changed"})
	require.NoError(t, err)
	for _, id := range []int64{1, 2} {
		stored := loadNowFuncRecord(t, e, id)
		requireTime(created, stored.Created)
		requireTime(now, stored.Updated)
	}

	// soft delete
	now = now.Add(time.Hour)
	gone := &nowFuncRecord{ID: 1}
	_, err = e.Delete(gone)
	require.NoError(t, err)
	requireTime(now, gone.Deleted)
	requireTime(now, loadNowFuncRecord(t, e, 1).Deleted)
}

func TestSetNowFuncDeleteWritebackMatchesStored(t *testing.T) {
	e := newNowFuncEngine(t)
	now := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	e.SetNowFunc(func() time.Time {
		now = now.Add(time.Minute) // advances on every call
		return now
	})

	_, err := e.Insert(&nowFuncRecord{ID: 1})
	require.NoError(t, err)
	r := &nowFuncRecord{ID: 1}
	_, err = e.Delete(r)
	require.NoError(t, err)
	require.False(t, r.Deleted.IsZero())
	require.True(t, loadNowFuncRecord(t, e, 1).Deleted.Equal(r.Deleted))
}

func TestSetNowFuncNoAutoTime(t *testing.T) {
	e := newNowFuncEngine(t)
	e.SetNowFunc(func() time.Time {
		t.Error("the clock must not be used with NoAutoTime")
		return time.Time{}
	})

	given := time.Date(1999, 1, 2, 3, 4, 5, 0, time.UTC)
	_, err := e.NoAutoTime().Insert(&nowFuncRecord{ID: 1, Created: given, Updated: given})
	require.NoError(t, err)
	changed := given.Add(time.Hour)
	_, err = e.NoAutoTime().ID(1).Cols("updated").Update(&nowFuncRecord{Updated: changed})
	require.NoError(t, err)

	stored := loadNowFuncRecord(t, e, 1)
	require.True(t, stored.Created.Equal(given))
	require.True(t, stored.Updated.Equal(changed))
}

func TestSetNowFuncDefaultAndPerEngine(t *testing.T) {
	mocked, other := newNowFuncEngine(t), newNowFuncEngine(t)
	fixed := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	mocked.SetNowFunc(func() time.Time { return fixed })

	requireSystemTime := func(e *Engine, id int64) {
		t.Helper()
		before := time.Now()
		r := &nowFuncRecord{ID: id}
		_, err := e.Insert(r)
		require.NoError(t, err)
		require.False(t, r.Created.Before(before))
		require.False(t, r.Created.After(time.Now()))
	}

	r := &nowFuncRecord{ID: 1}
	_, err := mocked.Insert(r)
	require.NoError(t, err)
	require.True(t, r.Created.Equal(fixed))
	requireSystemTime(other, 1) // never configured

	mocked.SetNowFunc(nil)
	requireSystemTime(mocked, 2)

	// compile-time check: EngineOptions stays comparable
	require.True(t, mocked.Options() == other.Options())
}
