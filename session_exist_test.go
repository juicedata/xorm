// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/internal/statements"
	"xorm.io/xorm/schemas"
)

type existCompositeItem struct {
	Key1 int64 `xorm:"pk 'key1'"`
	Key2 int64 `xorm:"pk 'key2'"`
	Name string
}

func (existCompositeItem) TableName() string { return "exist_composite_item" }

func newExistTestEngine(t *testing.T) *Engine {
	t.Helper()
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = e.Close() })
	// every connection to :memory: opens its own database
	e.SetMaxOpenConns(1)
	require.NoError(t, e.Sync(new(existCompositeItem)))
	_, err = e.Insert(&existCompositeItem{Key1: 1, Key2: 2, Name: "a"})
	require.NoError(t, err)
	return e
}

func TestExistIDWithoutModel(t *testing.T) {
	e := newExistTestEngine(t)

	// The primary key columns are unknown, so the ID must not be dropped silently.
	for _, id := range []any{1, schemas.PK{1, 2}, schemas.PK{8, 9}} {
		has, err := e.Table("exist_composite_item").ID(id).Exist()
		require.Error(t, err)
		require.True(t, statements.IsIDConditionWithNoTableErr(err), "unexpected error: %v", err)
		require.False(t, has)
	}
}

func TestExistIDErrorResetsSession(t *testing.T) {
	e := newExistTestEngine(t)
	session := e.NewSession()
	defer session.Close()

	_, err := session.Table("exist_composite_item").Where("name = ?", "missing").ID(1).Exist()
	require.True(t, statements.IsIDConditionWithNoTableErr(err), "unexpected error: %v", err)

	// neither the ID nor the condition may leak into the next query
	has, err := session.Table("exist_composite_item").Exist()
	require.NoError(t, err)
	require.True(t, has)
}

func TestExistKeepsSupportedForms(t *testing.T) {
	e := newExistTestEngine(t)
	const table = "exist_composite_item"

	for _, tc := range []struct {
		name  string
		exist func() (bool, error)
		want  bool
	}{
		{"model table composite hit", func() (bool, error) {
			return e.Table(new(existCompositeItem)).ID(schemas.PK{1, 2}).Exist()
		}, true},
		{"model table composite miss", func() (bool, error) {
			return e.Table(new(existCompositeItem)).ID(schemas.PK{1, 3}).Exist()
		}, false},
		{"string table with bean hit", func() (bool, error) {
			return e.Table(table).ID(schemas.PK{1, 2}).Exist(new(existCompositeItem))
		}, true},
		{"string table with bean miss", func() (bool, error) {
			return e.Table(table).ID(schemas.PK{2, 2}).Exist(new(existCompositeItem))
		}, false},
		{"string table only", func() (bool, error) {
			return e.Table(table).Exist()
		}, true},
		{"where hit", func() (bool, error) {
			return e.Table(table).Where("key1 = ? AND key2 = ?", 1, 2).Exist()
		}, true},
		{"where miss", func() (bool, error) {
			return e.Table(table).Where("key1 = ? AND key2 = ?", 1, 3).Exist()
		}, false},
		{"raw SQL hit", func() (bool, error) {
			return e.SQL("SELECT * FROM exist_composite_item WHERE key1 = ?", 1).Exist()
		}, true},
		{"raw SQL miss", func() (bool, error) {
			return e.SQL("SELECT * FROM exist_composite_item WHERE key1 = ?", 9).Exist()
		}, false},
		{"raw SQL still takes precedence over ID", func() (bool, error) {
			return e.SQL("SELECT * FROM exist_composite_item WHERE key1 = ?", 1).ID(9).Exist()
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			has, err := tc.exist()
			require.NoError(t, err)
			require.Equal(t, tc.want, has)
		})
	}
}
