// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"database/sql"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type updateRelationOwner struct {
	ID   int64 `xorm:"pk autoincr 'id'"`
	Name string
}

type updateRelationCode struct {
	Code string `xorm:"pk"`
	Name string
}

type updateRelationItem struct {
	ID    int64 `xorm:"pk autoincr 'id'"`
	Title string
	Owner updateRelationOwner  `xorm:"int null"`
	Ptr   *updateRelationOwner `xorm:"int null"`
	Code  updateRelationCode   `xorm:"varchar(20) null"`
}

// TestUpdateRelationPrimaryKey checks the stored primary keys of struct
// relations after an update, see https://gitea.com/xorm/xorm/issues/1492
func TestUpdateRelationPrimaryKey(t *testing.T) {
	type stored struct {
		title      string
		owner, ptr sql.NullInt64
		code       sql.NullString
	}
	num := func(v int64) sql.NullInt64 { return sql.NullInt64{Int64: v, Valid: true} }
	str := func(v string) sql.NullString { return sql.NullString{String: v, Valid: true} }

	all := func(s *Session) *Session { return s.AllCols() }
	plain := func(s *Session) *Session { return s }
	changed := updateRelationItem{
		Title: "new",
		Owner: updateRelationOwner{ID: 2},
		Ptr:   &updateRelationOwner{ID: 3},
		Code:  updateRelationCode{Code: "b"},
	}

	// every case starts from the row {"old", 1, 1, "a"}
	for _, tt := range []struct {
		name string
		opts func(*Session) *Session
		bean updateRelationItem
		want stored
	}{
		{"AllCols", all, changed, stored{"new", num(2), num(3), str("b")}},
		{
			"AllCols zero and nil", all, updateRelationItem{},
			stored{"", num(0), sql.NullInt64{}, str("")},
		},
		{
			"AllCols pointer to zero", all, updateRelationItem{Ptr: &updateRelationOwner{}},
			stored{"", num(0), num(0), str("")},
		},
		{
			"AllCols Nullable zero",
			func(s *Session) *Session { return s.Nullable("owner", "ptr", "code").AllCols() },
			updateRelationItem{Title: "new"},
			stored{"new", sql.NullInt64{}, sql.NullInt64{}, sql.NullString{}},
		},
		{
			"AllCols Nullable non-zero",
			func(s *Session) *Session { return s.Nullable("owner", "ptr", "code").AllCols() },
			changed, stored{"new", num(2), num(3), str("b")},
		},
		{
			"AllCols Omit",
			func(s *Session) *Session { return s.AllCols().Omit("owner") },
			changed, stored{"new", num(1), num(3), str("b")},
		},
		{
			"MustCols",
			func(s *Session) *Session { return s.MustCols("owner") },
			updateRelationItem{Title: "new"}, stored{"new", num(0), num(1), str("a")},
		},
		{"plain", plain, changed, stored{"new", num(2), num(3), str("b")}},
		{
			"plain zero and nil", plain, updateRelationItem{Title: "new"},
			stored{"new", num(1), num(1), str("a")},
		},
		{
			"plain pointer to zero", plain,
			updateRelationItem{Title: "new", Ptr: &updateRelationOwner{}},
			stored{"new", num(1), num(1), str("a")},
		},
		{
			"plain Nullable zero",
			func(s *Session) *Session { return s.Nullable("owner") },
			updateRelationItem{Title: "new"},
			stored{"new", sql.NullInt64{}, num(1), str("a")},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e, err := NewEngine("sqlite3", ":memory:")
			require.NoError(t, err)
			defer e.Close()
			e.SetMaxOpenConns(1)
			require.NoError(t, e.Sync(new(updateRelationItem)))

			item := updateRelationItem{
				Title: "old",
				Owner: updateRelationOwner{ID: 1},
				Ptr:   &updateRelationOwner{ID: 1},
				Code:  updateRelationCode{Code: "a"},
			}
			_, err = e.Insert(&item)
			require.NoError(t, err)

			session := e.NewSession()
			defer session.Close()
			affected, err := tt.opts(session.ID(item.ID)).Update(&tt.bean)
			require.NoError(t, err)
			require.EqualValues(t, 1, affected)

			// read the raw columns so that cascade loading is not involved
			var got stored
			require.NoError(t, e.DB().DB.QueryRow(
				"SELECT title, owner, ptr, code FROM update_relation_item WHERE id = ?", item.ID,
			).Scan(&got.title, &got.owner, &got.ptr, &got.code))
			require.Equal(t, tt.want, got)
		})
	}
}
