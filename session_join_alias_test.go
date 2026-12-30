// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
	"xorm.io/builder"
)

type joinAliasUser struct {
	ID   int64 `xorm:"pk 'id'"`
	Name string
}

type joinAliasScore struct {
	ID     int64 `xorm:"pk 'id'"`
	UserID int64 `xorm:"'user_id'"`
	Kind   string
	Score  int
}

func TestJoinBuilderAliasSQLite(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	e.SetMaxOpenConns(1)
	require.NoError(t, e.Sync(new(joinAliasUser), new(joinAliasScore)))
	_, err = e.Insert(
		[]joinAliasUser{{1, "a"}, {2, "b"}, {3, "c"}, {4, "d"}},
		[]joinAliasScore{
			{1, 1, "math", 90},
			{2, 1, "art", 70},
			{3, 2, "math", 80},
			{4, 2, "art", 95},
			{5, 3, "math", 10},
			{6, 4, "math", 85},
		},
	)
	require.NoError(t, err)

	type result struct {
		ID   int64 `xorm:"'id'"`
		Math int
		Art  int
	}
	sub := func(kind string) *builder.Builder {
		return builder.Select("user_id", "score").From("join_alias_score").Where(builder.Eq{"kind": kind})
	}

	// The same table is joined twice, so both aliases must be explicit. The
	// limit is smaller than the total, so FindAndCount runs a second query.
	var rows []result
	total, err := e.Table("join_alias_user").
		Select("join_alias_user.id, m.score AS math, `order`.score AS art").
		Join("INNER", []any{sub("math"), "m"}, "m.user_id = join_alias_user.id AND m.score > ?", 50).
		Join("LEFT", []any{*sub("art"), "order"}, "`order`.user_id = join_alias_user.id AND `order`.score > ?", 60).
		Where("join_alias_user.id < ?", 100).
		OrderBy("join_alias_user.id").
		Limit(2).
		FindAndCount(&rows)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, []result{{1, 90, 70}, {2, 80, 95}}, rows)

	// an invalid alias is reported by the query
	rows = nil
	err = e.Table("join_alias_user").Join("LEFT", []any{sub("math"), "m.x"}, "1=1").Find(&rows)
	require.ErrorContains(t, err, "alias")
}
