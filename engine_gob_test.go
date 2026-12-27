// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"path/filepath"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/caches"
	"xorm.io/xorm/schemas"
)

type (
	gobSingleFirst struct {
		ID   int64 `xorm:"pk autoincr 'id'"`
		Name string
	}
	gobBatchFirst struct {
		ID   int64 `xorm:"pk autoincr 'id'"`
		Name string
	}
)

// newGobTestEngine returns an engine on a local database file whose default
// cacher really encodes beans with gob.
func newGobTestEngine(t *testing.T, dir, table string) *Engine {
	t.Helper()
	engine, err := NewEngine("sqlite3", filepath.Join(dir, "test.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = engine.Close() })
	// not Sync, which would parse the model before the inserts do
	_, err = engine.Exec("CREATE TABLE IF NOT EXISTS `" + table + "` (`id` INTEGER PRIMARY KEY AUTOINCREMENT, `name` TEXT)")
	require.NoError(t, err)

	store, err := caches.NewLevelDBStore(filepath.Join(t.TempDir(), "cache"))
	require.NoError(t, err)
	t.Cleanup(store.Close)
	engine.SetDefaultCacher(caches.NewLRUCacher2(store, time.Hour, 100))
	return engine
}

// TestInsertGobRegister covers issue 1490: inserting a model alone on one
// engine and in a batch on another one panicked in gob.Register.
func TestInsertGobRegister(t *testing.T) {
	t.Run("single then batch", func(t *testing.T) {
		testInsertGobRegister[gobSingleFirst](t, "gob_single_first",
			&gobSingleFirst{Name: "a"}, []gobSingleFirst{{Name: "b"}, {Name: "c"}})
	})
	t.Run("batch then single", func(t *testing.T) {
		testInsertGobRegister[gobBatchFirst](t, "gob_batch_first",
			[]gobBatchFirst{{Name: "a"}, {Name: "b"}}, &gobBatchFirst{Name: "c"})
	})
}

func testInsertGobRegister[T gobSingleFirst | gobBatchFirst](t *testing.T, table string, first, second any) {
	dir := t.TempDir()
	var engine *Engine
	for _, beans := range []any{first, second} {
		engine = newGobTestEngine(t, dir, table)
		require.NotPanics(t, func() {
			_, err := engine.Insert(beans)
			require.NoError(t, err)
		})
	}

	want := []T{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}, {ID: 3, Name: "c"}}
	// the first round fills the cache, the second one reads from it
	for i := 0; i < 2; i++ {
		var values []T
		require.NoError(t, engine.Asc("id").Find(&values))
		require.Equal(t, want, values)

		var got T
		has, err := engine.ID(2).Get(&got)
		require.NoError(t, err)
		require.True(t, has)
		require.Equal(t, want[1], got)
	}

	sid, err := schemas.NewPK(int64(2)).ToString()
	require.NoError(t, err)
	require.IsType(t, new(T), engine.GetCacher(table).GetBean(table, sid))
}
