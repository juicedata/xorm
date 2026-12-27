// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"context"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/contexts"
)

type versionActionItem struct {
	ID      int64 `xorm:"pk 'id'"`
	Name    string
	Version int `xorm:"version"`
}

type versionSQLRecorder struct {
	sql  string
	args []any
}

func (r *versionSQLRecorder) BeforeProcess(c *contexts.ContextHook) (context.Context, error) {
	r.sql, r.args = c.SQL, c.Args
	return c.Ctx, nil
}

func (r *versionSQLRecorder) AfterProcess(*contexts.ContextHook) error { return nil }

func TestNoVersionAction(t *testing.T) {
	const (
		plainUpdate   = "UPDATE `version_action_item` SET `name` = ? WHERE `id`=?"
		versionUpdate = "UPDATE `version_action_item` SET `name` = ?, `version` = `version` + 1 WHERE `id`=? AND `version`=?"
	)

	for _, mode := range []struct {
		name     string
		apply    func(*Session) *Session
		disabled bool
	}{
		{"default", func(s *Session) *Session { return s }, false},
		{"NoVersionCheck", (*Session).NoVersionCheck, true},
		{"NoVersionAction", (*Session).NoVersionAction, true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			// setup stores row 1 with version 1.
			setup := func(t *testing.T) (*Engine, *Session, *versionSQLRecorder) {
				e, err := NewEngine("sqlite3", ":memory:")
				require.NoError(t, err)
				t.Cleanup(func() { e.Close() })
				require.NoError(t, e.Sync(new(versionActionItem)))
				_, err = e.Insert(&versionActionItem{ID: 1, Name: "initial"})
				require.NoError(t, err)
				rec := new(versionSQLRecorder)
				e.AddHook(rec)
				s := e.NewSession()
				t.Cleanup(func() { s.Close() })
				return e, s, rec
			}
			stored := func(t *testing.T, e *Engine, id int64) versionActionItem {
				var item versionActionItem
				has, err := e.ID(id).Get(&item)
				require.NoError(t, err)
				require.True(t, has)
				return item
			}

			t.Run("update with current version", func(t *testing.T) {
				e, s, rec := setup(t)
				item := versionActionItem{Name: "changed", Version: 1}
				n, err := mode.apply(s.ID(1)).Update(&item)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				wantSQL, wantArgs, wantVersion := versionUpdate, []any{"changed", 1, 1}, 2
				if mode.disabled {
					wantSQL, wantArgs, wantVersion = plainUpdate, []any{"changed", 1}, 1
				}
				require.Equal(t, wantSQL, rec.sql)
				require.EqualValues(t, wantArgs, rec.args)
				require.Equal(t, wantVersion, item.Version)
				require.Equal(t, versionActionItem{1, "changed", wantVersion}, stored(t, e, 1))
			})

			t.Run("update with stale version", func(t *testing.T) {
				e, s, _ := setup(t)
				n, err := mode.apply(s.ID(1)).Update(&versionActionItem{Name: "changed", Version: 9})
				require.NoError(t, err)
				want := versionActionItem{1, "initial", 1}
				if mode.disabled {
					want.Name = "changed"
				}
				require.Equal(t, mode.disabled, n == 1)
				require.Equal(t, want, stored(t, e, 1))
			})

			t.Run("insert", func(t *testing.T) {
				e, s, _ := setup(t)
				// Without version handling the value in the bean is stored as is.
				single := versionActionItem{ID: 2}
				batch := []*versionActionItem{{ID: 3}, {ID: 4, Version: 7}}
				_, err := mode.apply(s).Insert(&single)
				require.NoError(t, err)
				_, err = mode.apply(s).Insert(batch)
				require.NoError(t, err)
				want := []int{1, 1, 1}
				if mode.disabled {
					want = []int{0, 0, 7}
				}
				for i, item := range []*versionActionItem{&single, batch[0], batch[1]} {
					require.Equal(t, want[i], item.Version)
					require.Equal(t, want[i], stored(t, e, item.ID).Version)
				}
			})

			t.Run("delete keeps version as ordinary condition", func(t *testing.T) {
				e, s, _ := setup(t)
				n, err := mode.apply(s.ID(1)).Delete(&versionActionItem{Version: 9})
				require.NoError(t, err)
				require.Zero(t, n)
				require.Equal(t, 1, stored(t, e, 1).Version)
			})

			t.Run("next operation restores default", func(t *testing.T) {
				e, s, rec := setup(t)
				_, err := mode.apply(s.ID(1)).Update(&versionActionItem{Name: "first", Version: 1})
				require.NoError(t, err)
				item := versionActionItem{Name: "second", Version: stored(t, e, 1).Version}
				before := item.Version
				n, err := s.ID(1).Update(&item)
				require.NoError(t, err)
				require.EqualValues(t, 1, n)
				require.Equal(t, versionUpdate, rec.sql)
				require.Equal(t, before+1, item.Version)
				require.Equal(t, versionActionItem{1, "second", before + 1}, stored(t, e, 1))
			})
		})
	}
}
