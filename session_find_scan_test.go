// Copyright 2026 The Xorm Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package xorm

import (
	"runtime"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/require"

	"xorm.io/xorm/dialects"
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

func TestFindResetsReusedTimestampCell(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	_, err = e.Exec(`CREATE TABLE events (id INTEGER PRIMARY KEY, stamp TIMESTAMP)`)
	require.NoError(t, err)
	_, err = e.Exec(`INSERT INTO events VALUES (1, '2025-01-01 12:00:00'), (2, NULL), (3, '2025-01-02 12:00:00')`)
	require.NoError(t, err)

	// SQLite supplies the rows; Dameng's scanner leaves NULL timestamps untouched.
	e.driver = dialects.QueryDriver("dm")
	type event struct{ Stamp *string }
	var events []event
	require.NoError(t, e.SQL(`SELECT stamp FROM events ORDER BY id`).Find(&events))
	require.Len(t, events, 3)
	require.NotNil(t, events[0].Stamp)
	require.Nil(t, events[1].Stamp)
	require.NotNil(t, events[2].Stamp)
	require.NotEqual(t, *events[0].Stamp, *events[2].Stamp)
}

func BenchmarkFindRetainedCell(b *testing.B) {
	e := benchmarkEngine(b)
	// Only the ID cell escapes. The ignored blobs should be collectible even
	// while the caller still holds the result of the last query.
	const query = `WITH RECURSIVE ids(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i < 32)
		SELECT i AS id, zeroblob(524288) AS ignored FROM ids`
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	b.ResetTimer()
	var rows []retainingRow
	for i := 0; i < b.N; i++ {
		rows = nil
		if err := e.SQL(query).Find(&rows); err != nil {
			b.Fatal(err)
		}
	}
	b.StopTimer()
	require.Len(b, rows, 32)
	require.NotNil(b, rows[0].after)
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(rows)
	b.ReportMetric(float64(after.HeapAlloc)-float64(before.HeapAlloc), "retained-B")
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
