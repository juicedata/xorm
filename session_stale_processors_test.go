// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"testing"

	"github.com/stretchr/testify/require"
)

type staleProcessorRow struct {
	Id     int64 `xorm:"pk"`
	Value  int
	loaded int
}

func (*staleProcessorRow) TableName() string { return "stale_processor_row" }

func (r *staleProcessorRow) AfterLoad() { r.loaded++ }

// newStaleProcessorEngine stores three rows, of which the second cannot be scanned.
func newStaleProcessorEngine(t *testing.T) *Engine {
	t.Helper()
	engine, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, engine.Close()) })
	engine.SetMaxOpenConns(1)
	for _, query := range []string{
		"CREATE TABLE stale_processor_row (id INTEGER PRIMARY KEY, value)",
		"INSERT INTO stale_processor_row VALUES (1, 10), (2, 'invalid'), (3, 30)",
	} {
		_, err = engine.Exec(query)
		require.NoError(t, err)
	}
	return engine
}

func TestFailedFindDoesNotAffectNextOperation(t *testing.T) {
	t.Run("slice", func(t *testing.T) {
		session := newStaleProcessorEngine(t).NewSession()
		defer session.Close()

		var failed []*staleProcessorRow
		require.ErrorContains(t, session.Asc("id").Find(&failed), "invalid")
		require.Empty(t, failed)

		var rows []*staleProcessorRow
		require.NoError(t, session.Where("id = ?", 3).Find(&rows))
		require.Empty(t, failed)
		require.Len(t, rows, 1)
		require.EqualValues(t, 3, rows[0].Id)
		require.Equal(t, 1, rows[0].loaded)
	})

	t.Run("map", func(t *testing.T) {
		session := newStaleProcessorEngine(t).NewSession()
		defer session.Close()

		failed := make(map[int64]*staleProcessorRow)
		require.ErrorContains(t, session.Asc("id").Find(&failed), "invalid")

		var row staleProcessorRow
		has, err := session.ID(3).Get(&row)
		require.NoError(t, err)
		require.True(t, has)
		require.Empty(t, failed)
		require.Equal(t, 1, row.loaded)
	})
}

func TestFailedGetDoesNotAffectNextOperation(t *testing.T) {
	session := newStaleProcessorEngine(t).NewSession()
	defer session.Close()

	var failed, row staleProcessorRow
	_, err := session.ID(2).Get(&failed)
	require.ErrorContains(t, err, "invalid")
	has, err := session.ID(3).Get(&row)
	require.NoError(t, err)
	require.True(t, has)
	require.Zero(t, failed.loaded)
	require.Equal(t, 1, row.loaded)
}

func TestFailedRowsScanDoesNotAffectNextRow(t *testing.T) {
	rows, err := newStaleProcessorEngine(t).Asc("id").Rows(new(staleProcessorRow))
	require.NoError(t, err)
	defer rows.Close()

	var beans [3]staleProcessorRow
	for i := range beans {
		require.True(t, rows.Next())
		err := rows.Scan(&beans[i])
		if i == 1 {
			require.ErrorContains(t, err, "invalid")
		} else {
			require.NoError(t, err)
		}
	}
	require.False(t, rows.Next())
	require.NoError(t, rows.Err())
	require.Equal(t, 1, beans[0].loaded)
	require.Zero(t, beans[1].loaded)
	require.Equal(t, 1, beans[2].loaded)
}

func TestTruncateProcessorsKeepsOuterQueue(t *testing.T) {
	session := newStaleProcessorEngine(t).NewSession()
	defer session.Close()

	// A callback may use the session while an outer scan has rows queued.
	var outer, failed staleProcessorRow
	buildAfterProcessors(session, &outer)
	_, err := session.ID(2).Get(&failed)
	require.ErrorContains(t, err, "invalid")
	require.NoError(t, session.executeProcessors())
	require.Equal(t, 1, outer.loaded)
	require.Zero(t, failed.loaded)
}
