// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/caches"
)

type cacheFindRow struct {
	ID   int64 `xorm:"pk 'id'"`
	Name string
}

// beanMapCacher is a custom cacher that returns whatever its bean map holds,
// like a cacher which deserializes beans from an external store.
type beanMapCacher struct {
	caches.Cacher
	beans map[string]any
}

func (c *beanMapCacher) GetBean(_, id string) any      { return c.beans[id] }
func (c *beanMapCacher) PutBean(_, id string, obj any) { c.beans[id] = obj }

// TestFindUnusableCachedBean covers https://gitea.com/xorm/xorm/issues/991
func TestFindUnusableCachedBean(t *testing.T) {
	type otherRow struct {
		ID int64
	}

	e, err := NewEngine("sqlite3", "file:findUnusableCachedBean?mode=memory&cache=shared")
	require.NoError(t, err)
	defer e.Close()
	require.NoError(t, e.Sync(new(cacheFindRow)))
	want := []cacheFindRow{{1, "a"}, {2, "b"}, {3, "c"}}
	_, err = e.Insert(&want)
	require.NoError(t, err)
	capture := new(insertCapture)
	e.AddHook(capture)

	// Each finder returns the rows as values in result order.
	finders := []struct {
		name string
		find func(t *testing.T) []cacheFindRow
	}{
		{"Values", func(t *testing.T) []cacheFindRow {
			var rows []cacheFindRow
			require.NoError(t, e.Asc("id").Find(&rows))
			return rows
		}},
		{"Pointers", func(t *testing.T) []cacheFindRow {
			var rows []*cacheFindRow
			require.NoError(t, e.Asc("id").Find(&rows))
			got := make([]cacheFindRow, 0, len(rows))
			for _, row := range rows {
				require.NotNil(t, row)
				got = append(got, *row)
			}
			return got
		}},
		{"ValueMap", func(t *testing.T) []cacheFindRow {
			rows := make(map[int64]cacheFindRow)
			require.NoError(t, e.Asc("id").Find(&rows))
			require.Len(t, rows, len(want))
			return []cacheFindRow{rows[1], rows[2], rows[3]}
		}},
		{"PointerMap", func(t *testing.T) []cacheFindRow {
			rows := make(map[int64]*cacheFindRow)
			require.NoError(t, e.Asc("id").Find(&rows))
			require.Len(t, rows, len(want))
			got := make([]cacheFindRow, 0, len(rows))
			for id := int64(1); id <= 3; id++ {
				require.NotNil(t, rows[id])
				got = append(got, *rows[id])
			}
			return got
		}},
	}

	stale := &cacheFindRow{2, "stale"}
	unusable := []struct {
		name string
		bean any
	}{
		{"StructValue", *stale},
		{"TypedNil", (*cacheFindRow)(nil)},
		{"PointerToPointer", &stale},
		{"OtherStructValue", otherRow{2}},
		{"OtherStructPointer", &otherRow{2}},
		{"OtherTypedNil", (*otherRow)(nil)},
		{"String", "stale"},
		{"Map", map[string]any{"id": 2}},
	}

	for _, finder := range finders {
		t.Run(finder.name, func(t *testing.T) {
			for _, tc := range unusable {
				t.Run(tc.name, func(t *testing.T) {
					cacher := &beanMapCacher{
						Cacher: caches.NewLRUCacher(caches.NewMemoryStore(), 10),
						beans:  make(map[string]any),
					}
					e.SetDefaultCacher(cacher)
					require.Equal(t, want, finder.find(t))
					require.Len(t, cacher.beans, len(want))

					// A usable cache serves every row without a query.
					before := len(capture.sqls)
					require.Equal(t, want, finder.find(t))
					require.Len(t, capture.sqls, before)

					// Only the unusable bean is reloaded, in its original position.
					sid := beanCacheID(t, cacher, 2)
					cacher.beans[sid] = tc.bean
					require.Equal(t, want, finder.find(t))
					require.Len(t, capture.sqls, before+1)
					require.Equal(t, []any{int64(2)}, capture.args[before])

					// The reload replaced the unusable bean.
					require.Equal(t, &want[1], cacher.beans[sid])
					require.Equal(t, want, finder.find(t))
					require.Len(t, capture.sqls, before+1)
				})
			}
		})
	}
}

func beanCacheID(t *testing.T, c *beanMapCacher, id int64) string {
	t.Helper()
	for sid, bean := range c.beans {
		if row, ok := bean.(*cacheFindRow); ok && row.ID == id {
			return sid
		}
	}
	require.FailNow(t, "bean is not cached", "id %d", id)
	return ""
}
