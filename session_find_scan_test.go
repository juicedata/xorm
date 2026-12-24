// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"
)

type retainingRow struct {
	ID            int64 `xorm:"pk 'id'"`
	before, after Cell
}

func (r *retainingRow) BeforeSet(name string, cell Cell) {
	if name == "id" {
		r.before = cell
	}
}

func (r *retainingRow) AfterSet(name string, cell Cell) {
	if name == "id" {
		r.after = cell
	}
}

func TestFindScanCellLifetime(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	type record struct {
		ID   int64 `xorm:"pk 'id'"`
		Name string
	}
	const query = `SELECT 1 AS id, 'first' AS name UNION ALL SELECT 2, NULL UNION ALL SELECT 3, 'last'`
	var rows []*record
	require.NoError(t, e.SQL(query).Find(&rows))
	require.Equal(t, []*record{{1, "first"}, {2, ""}, {3, "last"}}, rows)

	byID := make(map[int64]record)
	require.NoError(t, e.SQL(query).Find(&byID))
	require.Len(t, byID, len(rows))
	for _, row := range rows {
		require.Equal(t, *row, byID[row.ID])
	}

	var retained []retainingRow
	require.NoError(t, e.SQL(`SELECT 1 AS id UNION ALL SELECT 2`).Find(&retained))
	require.Len(t, retained, 2)
	for i, row := range retained {
		require.Equal(t, int64(i+1), *row.before)
		require.Equal(t, int64(i+1), *row.after)
	}
}
