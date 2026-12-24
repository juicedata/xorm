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

type batchWriteback struct {
	ID      int64     `xorm:"pk 'id'"`
	Created time.Time `xorm:"created"`
	Updated time.Time `xorm:"updated"`
	Version int       `xorm:"version"`
	started time.Time
}

func (r *batchWriteback) BeforeInsert() {
	// Separate rows even on platforms with coarse clock resolution.
	if r.ID == 2 {
		time.Sleep(20 * time.Millisecond)
	}
	r.started = time.Now()
}

func TestBatchWriteback(t *testing.T) {
	e, err := NewEngine("sqlite3", ":memory:")
	require.NoError(t, err)
	defer e.Close()
	require.NoError(t, e.Sync(new(batchWriteback)))
	rows := []*batchWriteback{{ID: 1}, {ID: 2}}
	_, err = e.Insert(rows)
	require.NoError(t, err)
	for _, row := range rows {
		require.False(t, row.Created.Before(row.started))
		require.False(t, row.Updated.Before(row.started))
		require.Equal(t, 1, row.Version)
	}
	require.True(t, rows[0].Created.Before(rows[1].started))
	require.True(t, rows[0].Updated.Before(rows[1].started))

	invalid := []batchWriteback{{ID: 3}, {ID: 1}}
	_, err = e.Insert(&invalid)
	require.Error(t, err)
	for _, row := range invalid {
		require.Zero(t, row.Created)
		require.Zero(t, row.Updated)
		require.Zero(t, row.Version)
	}
}
